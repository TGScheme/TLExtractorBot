package java

import (
	"maps"
	"slices"
	"strings"

	"github.com/TGScheme/TLExtractorBot/internal/consts"
	sitter "github.com/tree-sitter/go-tree-sitter"
)

type deobfuscator struct {
	parser  *sitter.Parser
	classes map[string]*obfuscatedClass
	names   map[string]string
	parents map[string]string
	types   map[string]map[string]bool
}

func deobfuscate(workDir string, language *sitter.Language, contentFiles map[string]string) (bool, error) {
	classes, err := readObfuscatedClasses(workDir, language)
	if err != nil {
		return false, err
	}
	defer func() {
		for _, class := range classes {
			class.tree.Close()
		}
	}()
	parser := sitter.NewParser()
	defer parser.Close()
	if err = parser.SetLanguage(language); err != nil {
		return false, err
	}
	d := &deobfuscator{
		parser:  parser,
		classes: classes,
		names:   make(map[string]string),
		parents: make(map[string]string),
		types:   make(map[string]map[string]bool),
	}
	if !d.hasNamedClasses() {
		return false, nil
	}
	for _, content := range contentFiles {
		d.collectTypes([]byte(content))
	}
	for _, class := range classes {
		d.collectTypes(class.src)
	}
	d.assignNames()
	generated := d.generate()
	if existing, ok := contentFiles[consts.TlgenParent]; ok {
		contentFiles[consts.TlgenParent] = strings.TrimSuffix(strings.TrimSpace(existing), "}") + generated + "}"
	} else {
		contentFiles[consts.TlgenParent] = "public class " + consts.TlgenParent + " {\n" + generated + "}"
	}
	for name, content := range contentFiles {
		contentFiles[name] = d.rewrite(content)
	}
	return true, nil
}

func (d *deobfuscator) hasNamedClasses() bool {
	for _, class := range d.classes {
		if class.tlName != "" || len(class.cases) > 0 || len(class.constants) > 0 {
			return true
		}
	}
	return false
}

func (d *deobfuscator) parse(src []byte) *sitter.Tree {
	return d.parser.Parse(src, nil)
}

func (d *deobfuscator) collectTypes(src []byte) {
	tree := d.parse(src)
	defer tree.Close()
	walkNodes(tree.RootNode(), func(n *sitter.Node) bool {
		switch n.Kind() {
		case "cast_expression":
			if name, ok := deserializedName(n.ChildByFieldName("value"), src); ok {
				d.addType(n.ChildByFieldName("type").Utf8Text(src), name)
			}
		case "method_declaration", "lambda_expression":
			d.collectParseFailures(n, src)
		}
		return true
	})
}

func (d *deobfuscator) addType(class, name string) {
	if d.types[class] == nil {
		d.types[class] = make(map[string]bool)
	}
	d.types[class][name] = true
}

func (d *deobfuscator) collectParseFailures(method *sitter.Node, src []byte) {
	walkNodes(method, func(n *sitter.Node) bool {
		if n.Kind() != "if_statement" {
			return true
		}
		variable, ok := nullCheck(n.ChildByFieldName("condition"), src)
		if !ok {
			return true
		}
		name := parseFailureName(n.ChildByFieldName("consequence"), src)
		if name == "" {
			return true
		}
		if class := localType(method, variable, src); class != "" {
			d.addType(class, name)
		}
		return true
	})
}

func nullCheck(condition *sitter.Node, src []byte) (string, bool) {
	if condition == nil || condition.NamedChildCount() != 1 {
		return "", false
	}
	check := condition.NamedChild(0)
	if check.Kind() != "binary_expression" || check.ChildByFieldName("operator").Utf8Text(src) != "==" {
		return "", false
	}
	left, right := check.ChildByFieldName("left"), check.ChildByFieldName("right")
	if left.Kind() != "identifier" || right.Kind() != "null_literal" {
		return "", false
	}
	return left.Utf8Text(src), true
}

func parseFailureName(node *sitter.Node, src []byte) string {
	var found string
	walkNodes(node, func(n *sitter.Node) bool {
		if found != "" {
			return false
		}
		if n.Kind() != "method_invocation" || n.ChildByFieldName("name").Utf8Text(src) != "doThrowOrLog" {
			return true
		}
		if args := n.ChildByFieldName("arguments"); args != nil && args.NamedChildCount() == 4 && args.NamedChild(1).Kind() == "string_literal" {
			found = stringLiteral(args.NamedChild(1), src)
		}
		return false
	})
	return found
}

func localType(scope *sitter.Node, variable string, src []byte) string {
	var found string
	walkNodes(scope, func(n *sitter.Node) bool {
		if found != "" {
			return false
		}
		if n.Kind() != "local_variable_declaration" {
			return true
		}
		for i := uint(0); i < n.NamedChildCount(); i++ {
			declarator := n.NamedChild(i)
			if declarator.Kind() == "variable_declarator" && declarator.ChildByFieldName("name").Utf8Text(src) == variable {
				found = n.ChildByFieldName("type").Utf8Text(src)
				return false
			}
		}
		return true
	})
	return found
}

func deserializedName(call *sitter.Node, src []byte) (string, bool) {
	if call == nil || call.Kind() != "method_invocation" {
		return "", false
	}
	object, name := call.ChildByFieldName("object"), call.ChildByFieldName("name")
	if object == nil || object.Utf8Text(src) != "TLObject" || name.Utf8Text(src) != "TLdeserialize" {
		return "", false
	}
	args := call.ChildByFieldName("arguments")
	if args == nil || args.NamedChildCount() != 5 || args.NamedChild(0).Kind() != "string_literal" {
		return "", false
	}
	return stringLiteral(args.NamedChild(0), src), true
}

func isTypeName(name string) bool {
	leaf := name[strings.LastIndex(name, ".")+1:]
	return leaf != "" && leaf[0] >= 'A' && leaf[0] <= 'Z'
}

func (d *deobfuscator) castType(class string) string {
	var found []string
	for name := range d.types[class] {
		if isTypeName(name) {
			found = append(found, name)
		}
	}
	if len(found) != 1 {
		return ""
	}
	return found[0]
}

func javaName(tlName string) string {
	return strings.ReplaceAll(tlName, ".", "_")
}

func (d *deobfuscator) assignNames() {
	included := make(map[string]bool)
	for _, name := range slices.Sorted(maps.Keys(d.classes)) {
		class := d.classes[name]
		if len(class.constants) > 0 {
			included[name] = true
			continue
		}
		if class.abstract || (class.tlName == "" && len(class.cases) == 0) {
			continue
		}
		if class.tlName != "" {
			d.names[name] = "TL_" + javaName(class.tlName)
		}
		for parent := class.parent; d.classes[parent] != nil && !included[parent]; parent = d.classes[parent].parent {
			included[parent] = true
		}
		if typeName := d.castType(name); typeName != "" && class.parent == "TLObject" {
			d.parents[name] = javaName(typeName)
		}
	}
	for name := range included {
		if d.names[name] != "" {
			continue
		}
		if typeName := d.castType(name); typeName != "" {
			d.names[name] = javaName(typeName)
		} else {
			d.names[name] = consts.ObfuscatedTypePrefix + strings.ToUpper(name[:1]) + name[1:]
		}
	}
}

func (d *deobfuscator) parentOf(name string) string {
	if parent, ok := d.parents[name]; ok {
		return parent
	}
	class := d.classes[name]
	if renamed, ok := d.names[class.parent]; ok {
		return renamed
	}
	return class.parent
}

func (d *deobfuscator) generate() string {
	var out strings.Builder
	declared := make(map[string]bool)
	for _, name := range slices.Sorted(maps.Keys(d.classes)) {
		class := d.classes[name]
		body := class.decl.ChildByFieldName("body")
		switch {
		case len(class.constants) > 0:
			out.WriteString(d.enumClasses(class))
		case len(class.cases) > 0:
			for _, item := range class.cases {
				out.WriteString("public static class TL_" + javaName(item.tlName) + " extends " + d.parentOf(name) + " {\n")
				out.WriteString(class.caseBody(item.label))
				out.WriteString("}\n\n")
			}
		case d.names[name] != "":
			if parent, ok := d.parents[name]; ok && !declared[parent] {
				declared[parent] = true
				out.WriteString("public static abstract class " + parent + " extends TLObject {\n}\n\n")
			}
			modifier := "public static class "
			if class.abstract {
				modifier = "public static abstract class "
			}
			out.WriteString(modifier + d.names[name] + " extends " + d.parentOf(name) + " ")
			out.Write(class.src[body.StartByte():body.EndByte()])
			out.WriteString("\n\n")
		}
	}
	return out.String()
}

func (d *deobfuscator) enumClasses(class *obfuscatedClass) string {
	var out strings.Builder
	typeName := d.names[class.name]
	out.WriteString("public static abstract class " + typeName + " extends TLObject {\n}\n\n")
	namespace := ""
	if typeName == javaName(d.castType(class.name)) {
		if dot := strings.LastIndex(d.castType(class.name), "."); dot >= 0 {
			namespace = d.castType(class.name)[:dot] + "."
		}
	}
	for _, constant := range class.constants {
		tlName := constant.name
		if !strings.Contains(tlName, ".") {
			tlName = namespace + tlName
		}
		out.WriteString("public static class TL_" + javaName(tlName) + " extends " + typeName + " {\n")
		out.WriteString("public void serializeToStream(OutputSerializedData outputSerializedData) {\n")
		out.WriteString("outputSerializedData.writeInt32(" + constant.id + ");\n}\n}\n\n")
	}
	return out.String()
}

func (class *obfuscatedClass) caseBody(label string) string {
	var out strings.Builder
	body := class.decl.ChildByFieldName("body")
	for i := uint(0); i < body.NamedChildCount(); i++ {
		member := body.NamedChild(i)
		switch member.Kind() {
		case "field_declaration":
			out.WriteString(member.Utf8Text(class.src) + "\n")
		case "method_declaration":
			block := member.ChildByFieldName("body")
			if block == nil {
				continue
			}
			groups := switchGroups(block, class.src)
			if groups == nil {
				out.WriteString(member.Utf8Text(class.src) + "\n")
				continue
			}
			if group := groupFor(groups, label); group != nil {
				out.Write(class.src[member.StartByte():block.StartByte()])
				out.WriteString("{\n")
				out.WriteString(groupStatements(group.statements, class.src))
				out.WriteString("\n}\n")
			}
		}
	}
	return out.String()
}

func groupStatements(group *sitter.Node, src []byte) string {
	for i := uint(0); i < group.NamedChildCount(); i++ {
		if child := group.NamedChild(i); child.Kind() != "switch_label" {
			return string(src[child.StartByte():group.EndByte()])
		}
	}
	return ""
}

type edit struct {
	start, end uint
	text       string
}

func (d *deobfuscator) rename(name string) string {
	if renamed, ok := d.names[name]; ok {
		return renamed
	}
	return name
}

func (d *deobfuscator) rewrite(content string) string {
	src := []byte(content)
	tree := d.parse(src)
	defer tree.Close()
	var edits []edit
	var method *sitter.Node
	var visit func(n *sitter.Node, parent *sitter.Node)
	visit = func(n *sitter.Node, parent *sitter.Node) {
		if n.Kind() == "method_declaration" {
			method = n
		}
		if replacement, ok := d.enumRead(n, method, src); ok {
			edits = append(edits, edit{start: n.StartByte(), end: n.EndByte(), text: replacement})
			return
		}
		if replacement, ok := d.replacement(n, src); ok {
			edits = append(edits, edit{start: n.StartByte(), end: n.EndByte(), text: replacement})
			return
		}
		switch n.Kind() {
		case "type_identifier":
			if renamed, ok := d.names[n.Utf8Text(src)]; ok {
				edits = append(edits, edit{start: n.StartByte(), end: n.EndByte(), text: renamed})
			}
		case "identifier":
			if parent != nil && isReceiver(n, parent) {
				if renamed, ok := d.names[n.Utf8Text(src)]; ok {
					edits = append(edits, edit{start: n.StartByte(), end: n.EndByte(), text: renamed})
				}
			}
		}
		for i := uint(0); i < n.ChildCount(); i++ {
			visit(n.Child(i), n)
		}
	}
	visit(tree.RootNode(), nil)
	if len(edits) == 0 {
		return content
	}
	var out strings.Builder
	last := uint(0)
	for _, e := range edits {
		out.Write(src[last:e.start])
		out.WriteString(e.text)
		last = e.end
	}
	out.Write(src[last:])
	return out.String()
}

func (d *deobfuscator) enumRead(n, method *sitter.Node, src []byte) (string, bool) {
	if method == nil || n.Kind() != "assignment_expression" {
		return "", false
	}
	left, right := n.ChildByFieldName("left"), n.ChildByFieldName("right")
	if left.Kind() != "field_access" || right.Kind() != "identifier" {
		return "", false
	}
	class, ok := d.classes[localType(method, right.Utf8Text(src), src)]
	if !ok || len(class.constants) == 0 {
		return "", false
	}
	return left.Utf8Text(src) + " = " + d.rename(class.name) + ".TLdeserialize(inputSerializedData, inputSerializedData.readInt32(z), z)", true
}

func isReceiver(n, parent *sitter.Node) bool {
	switch parent.Kind() {
	case "method_invocation", "field_access":
		object := parent.ChildByFieldName("object")
		return object != nil && object.Id() == n.Id()
	case "method_reference":
		return parent.Child(0) != nil && parent.Child(0).Id() == n.Id()
	}
	return false
}

func (d *deobfuscator) replacement(n *sitter.Node, src []byte) (string, bool) {
	switch n.Kind() {
	case "cast_expression":
		value := n.ChildByFieldName("value")
		if _, ok := deserializedName(value, src); !ok {
			return "", false
		}
		args := value.ChildByFieldName("arguments")
		return d.rename(n.ChildByFieldName("type").Utf8Text(src)) + ".TLdeserialize(" +
			args.NamedChild(2).Utf8Text(src) + ", " + args.NamedChild(3).Utf8Text(src) + ", " + args.NamedChild(4).Utf8Text(src) + ")", true
	case "method_invocation":
		object, name := n.ChildByFieldName("object"), n.ChildByFieldName("name")
		if object == nil {
			return "", false
		}
		class, ok := d.classes[object.Utf8Text(src)]
		if !ok || class.deserializes == "" || name.Utf8Text(src) != class.deserializes {
			return "", false
		}
		return d.rename(class.name) + ".TLdeserialize" + n.ChildByFieldName("arguments").Utf8Text(src), true
	case "object_creation_expression":
		class, ok := d.classes[n.ChildByFieldName("type").Utf8Text(src)]
		if !ok || !class.deserializer {
			return "", false
		}
		element := d.element(class, n.ChildByFieldName("arguments"), src)
		if element == "" {
			return "", false
		}
		return element + "::TLdeserialize", true
	}
	return "", false
}

func (d *deobfuscator) element(class *obfuscatedClass, args *sitter.Node, src []byte) string {
	expr, ok := class.elements[""]
	if !ok {
		if args == nil || args.NamedChildCount() != 1 {
			return ""
		}
		label := args.NamedChild(0)
		if label.Kind() == "cast_expression" {
			label = label.ChildByFieldName("value")
		}
		if expr, ok = class.elements[label.Utf8Text(src)]; !ok {
			if expr, ok = class.elements["default"]; !ok {
				return ""
			}
		}
	}
	switch expr.Kind() {
	case "cast_expression":
		if _, ok := deserializedName(expr.ChildByFieldName("value"), class.src); ok {
			return d.rename(expr.ChildByFieldName("type").Utf8Text(class.src))
		}
	case "identifier":
		if local := localType(class.decl, expr.Utf8Text(class.src), class.src); d.classes[local] != nil {
			return d.rename(local)
		}
	case "method_invocation":
		object, name := expr.ChildByFieldName("object"), expr.ChildByFieldName("name")
		if object == nil {
			return ""
		}
		receiver := object.Utf8Text(class.src)
		if name.Utf8Text(class.src) == "TLdeserialize" {
			return d.rename(receiver)
		}
		if target, ok := d.classes[receiver]; ok && target.deserializes == name.Utf8Text(class.src) {
			return d.rename(receiver)
		}
	}
	return ""
}
