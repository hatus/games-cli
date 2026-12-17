package config

import (
	"bytes"
	"cmp"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"unicode/utf8"

	"go.yaml.in/yaml/v3"
)

// Save grava em <dir>/<game>.yaml as chaves de changes e só elas: gravar tudo
// congelaria os padrões no arquivo. Comentários e o resto do arquivo ficam como
// estavam. Um arquivo que não é um mapa YAML não é tocado. Um link simbólico
// continua link, e quem muda é o alvo.
func Save(dir, game string, schema []Field, changes Values) error {
	if len(changes) == 0 {
		return nil
	}
	path := filepath.Join(dir, game+".yaml")
	if err := save(path, schema, changes); err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	return nil
}

// systemErrors são os erros de gravação com nome em português.
var systemErrors = []struct {
	err  error
	text string
}{
	{fs.ErrPermission, "permissão negada"},
	{syscall.EROFS, "disco somente leitura"},
	{syscall.ENOSPC, "disco cheio"},
	{syscall.EDQUOT, "cota de disco esgotada"},
	{syscall.ENOTDIR, "o caminho da config não é uma pasta"},
	{syscall.EISDIR, "o arquivo de config é uma pasta"},
}

// SaveReason é o motivo curto de uma falha de Save, em português e sem o caminho,
// para mostrar na tela.
func SaveReason(err error) string {
	for _, known := range systemErrors {
		if errors.Is(err, known.err) {
			return known.text
		}
	}
	if _, system := errors.AsType[syscall.Errno](err); system {
		return "erro do sistema ao gravar"
	}
	if inner := errors.Unwrap(err); inner != nil {
		return inner.Error() // sem o caminho que o Save põe na frente
	}
	return err.Error()
}

func save(path string, schema []Field, changes Values) error {
	target, mode, data, err := readTarget(path)
	if err != nil {
		return err
	}
	doc, root, err := parseDocument(data)
	switch {
	case errors.Is(err, errNotMapping):
		return fmt.Errorf("%w, nada gravado", err)
	case err != nil:
		return fmt.Errorf("YAML inválido, nada gravado (%w)", err)
	}

	fields := newLoader(schema).fields
	nodes := map[string]*yaml.Node{}
	for key, value := range changes {
		field, ok := fields[key]
		if !ok {
			return fmt.Errorf("chave desconhecida '%s'", key)
		}
		node, err := scalar(field, value)
		if err != nil {
			return err
		}
		nodes[key] = node
	}

	out, ok := []byte(nil), false
	if root != nil {
		out, ok = patch(data, root, nodes)
	}
	if !ok {
		if out, err = rewrite(data, &doc, root, nodes); err != nil {
			return err
		}
	}
	if err := verify(data, out, schema, changes); err != nil {
		return err
	}
	return writeFile(target, out, mode)
}

// readTarget acha o arquivo que path nomeia, seguindo links, e o lê. Arquivo
// ausente vem vazio, com o modo padrão.
func readTarget(path string) (target string, mode fs.FileMode, data []byte, err error) {
	target, err = filepath.EvalSymlinks(path)
	if errors.Is(err, fs.ErrNotExist) {
		if _, lerr := os.Lstat(path); lerr == nil {
			return "", 0, nil, errors.New("link simbólico quebrado, nada gravado")
		}
		return path, 0o644, nil, nil
	}
	if err != nil {
		return "", 0, nil, err
	}
	info, err := os.Stat(target)
	if err != nil {
		return "", 0, nil, err
	}
	data, err = os.ReadFile(target)
	return target, info.Mode().Perm(), data, err
}

// scalar é o nó YAML do valor de uma chave.
func scalar(field Field, value any) (*yaml.Node, error) {
	node := &yaml.Node{Kind: yaml.ScalarNode}
	ok := false
	switch typed := value.(type) {
	case bool:
		node.Tag, node.Value, ok = "!!bool", strconv.FormatBool(typed), field.Kind == Bool
	case int:
		node.Tag, node.Value, ok = "!!int", strconv.Itoa(typed), field.Kind == Int
	case string:
		node.Tag, node.Value, ok = "!!str", typed, field.Kind == String
	}
	if !ok {
		return nil, fmt.Errorf("tipo errado em '%s'", field.Key)
	}
	if _, valid := parse(field, node); !valid {
		return nil, fmt.Errorf("valor inválido em '%s' (%s)", field.Key, node.Value)
	}
	return node, nil
}

// lookup devolve o valor da chave num mapa; repetida, vale a última, como no merge.
func lookup(mapping *yaml.Node, key string) *yaml.Node {
	var found *yaml.Node
	for i := 0; i+1 < len(mapping.Content); i += 2 {
		if mapping.Content[i].Value == key {
			found = mapping.Content[i+1]
		}
	}
	return found
}

type edit struct {
	start, end int
	text       string
}

// patch troca só os bytes de cada valor, sem reescrever o arquivo. ok é falso se
// alguma chave não existe ou não dá para localizar com segurança.
func patch(data []byte, root *yaml.Node, nodes map[string]*yaml.Node) (out []byte, ok bool) {
	var edits []edit
	for key, value := range nodes {
		node := root
		for part := range strings.SplitSeq(key, ".") {
			if node.Kind != yaml.MappingNode {
				return nil, false
			}
			if node = lookup(node, part); node == nil {
				return nil, false
			}
		}
		start, end, ok := token(data, node)
		if !ok {
			return nil, false
		}
		text, err := yaml.Marshal(value)
		if err != nil {
			return nil, false
		}
		edits = append(edits, edit{start, end, strings.TrimSuffix(string(text), "\n")})
	}
	// do fim para o começo, para as posições anteriores continuarem valendo
	slices.SortFunc(edits, func(left, right edit) int { return cmp.Compare(right.start, left.start) })
	out = slices.Clone(data)
	for _, change := range edits {
		out = slices.Concat(out[:change.start], []byte(change.text), out[change.end:])
	}
	return out, true
}

// token acha em data os bytes de um escalar de uma linha.
func token(data []byte, node *yaml.Node) (start, end int, ok bool) {
	if node.Kind != yaml.ScalarNode || node.Value == "" {
		return 0, 0, false
	}
	for range node.Line - 1 {
		i := bytes.IndexByte(data[start:], '\n')
		if i < 0 {
			return 0, 0, false
		}
		start += i + 1
	}
	for range node.Column - 1 { // a coluna conta caracteres, não bytes
		if start >= len(data) {
			return 0, 0, false
		}
		_, size := utf8.DecodeRune(data[start:])
		start += size
	}
	if start >= len(data) {
		return 0, 0, false
	}
	rest := data[start:]
	if quote := rest[0]; quote == '"' || quote == '\'' {
		end := bytes.IndexByte(rest[1:], quote)
		if end < 0 || string(rest[1:1+end]) != node.Value {
			return 0, 0, false
		}
		return start, start + end + 2, true
	}
	if !bytes.HasPrefix(rest, []byte(node.Value)) {
		return 0, 0, false
	}
	return start, start + len(node.Value), true
}

// rewrite muda a árvore, criando as chaves que faltam no grupo certo, e a codifica
// de novo. Os comentários ficam; linhas em branco podem sumir.
func rewrite(data []byte, doc, root *yaml.Node, nodes map[string]*yaml.Node) ([]byte, error) {
	empty := root == nil
	// um ~ explícito é um nó nulo: o mapa entra no lugar dele, como num arquivo com chaves
	null := empty && len(doc.Content) > 0
	if empty {
		root = &yaml.Node{Kind: yaml.MappingNode}
	}
	if !empty || null {
		if err := singleDocument(data); err != nil {
			return nil, err
		}
	}
	for _, key := range slices.Sorted(maps.Keys(nodes)) {
		set(root, strings.Split(key, "."), nodes[key])
	}
	var buf bytes.Buffer
	switch {
	case null:
		// os comentários do ~ vão para cima das chaves
		old := doc.Content[0]
		root.HeadComment = strings.Join(slices.DeleteFunc(
			[]string{old.HeadComment, old.LineComment, old.FootComment},
			func(chunk string) bool { return chunk == "" }), "\n")
		doc.Content[0] = root
	case empty:
		// arquivo vazio ou só com comentários: eles ficam, as chaves vão depois
		if text := bytes.TrimRight(data, "\n"); len(text) > 0 {
			buf.Write(text)
			buf.WriteString("\n")
		}
		doc = root
	}
	enc := yaml.NewEncoder(&buf)
	enc.SetIndent(2)
	if err := enc.Encode(doc); err != nil {
		return nil, err
	}
	if err := enc.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// singleDocument recusa reescrever um arquivo com vários documentos: só o
// primeiro sobreviveria.
func singleDocument(data []byte) error {
	dec := yaml.NewDecoder(bytes.NewReader(data))
	var node yaml.Node
	if err := dec.Decode(&node); err != nil {
		return err
	}
	if err := dec.Decode(&node); !errors.Is(err, io.EOF) {
		return errors.New("há mais de um documento YAML, nada gravado")
	}
	return nil
}

func set(mapping *yaml.Node, path []string, value *yaml.Node) {
	node := lookup(mapping, path[0])
	if node == nil {
		node = &yaml.Node{Kind: yaml.MappingNode}
		mapping.Content = append(mapping.Content, &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: path[0]}, node)
	}
	if len(path) == 1 {
		node.Kind, node.Tag, node.Value = value.Kind, value.Tag, value.Value
		node.Style, node.Content, node.Alias = 0, nil, nil
		return
	}
	if node.Kind != yaml.MappingNode {
		node.Kind, node.Tag, node.Value = yaml.MappingNode, "", ""
		node.Style, node.Content, node.Alias = 0, nil, nil
	}
	set(node, path[1:], value)
}

// verify relê o resultado como o Load: as chaves mudadas têm o valor novo, e as
// outras, o de antes.
func verify(before, after []byte, schema []Field, changes Values) error {
	read := func(data []byte) (Values, error) {
		builder := newLoader(schema)
		_, root, err := parseDocument(data)
		if root != nil {
			builder.merge(root, "")
		}
		return builder.values, err
	}
	want, err := read(before)
	if err != nil {
		return err
	}
	maps.Copy(want, changes)
	got, err := read(after)
	if err != nil || !maps.Equal(want, got) {
		return errors.New("não deu para editar sem mudar outras chaves, nada gravado")
	}
	return nil
}

// writeFile troca o arquivo de uma vez: temporário no mesmo diretório e rename.
func writeFile(path string, data []byte, mode fs.FileMode) (err error) {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, "."+filepath.Base(path)+".*")
	if err != nil {
		return err
	}
	defer func() {
		if err != nil {
			_ = tmp.Close()
			_ = os.Remove(tmp.Name())
		}
	}()
	if _, err := tmp.Write(data); err != nil {
		return err
	}
	if err := tmp.Chmod(mode); err != nil {
		return err
	}
	if err := tmp.Sync(); err != nil {
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}
