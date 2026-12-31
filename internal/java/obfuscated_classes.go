package java

import (
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/TGScheme/TLExtractorBot/internal/consts"
	sitter "github.com/tree-sitter/go-tree-sitter"
)

type obfuscatedClass struct {
	name         string
	parent       string
	abstract     bool
	deserializer bool
	src          []byte
	tree         *sitter.Tree
	decl         *sitter.Node
	tlName       string
	cases        []obfuscatedCase
	deserializes string
	elements     map[string]*sitter.Node
	constants    []enumConstant
	selector     string
}

type enumConstant struct {
	name string
	id   string
}

type obfuscatedCase struct {
	label  string
	tlName string
}

func readObfuscatedClasses(workDir string, language *sitter.Language) (map[string]*obfuscatedClass, error) {
	root := path.Join(workDir, consts.TempSourcesRoot)
	skipped := []string{path.Join(workDir, consts.TempSources), path.Join(workDir, consts.TempTlgen)}
	classes := make(map[string]*obfuscatedClass)
	parser := sitter.NewParser()
	defer parser.Close()
	if err := parser.SetLanguage(language); err != nil {
		return nil, err
	}
	err := filepath.WalkDir(root, func(file string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			if slices.Contains(skipped, file) {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(file, ".java") {
			return nil
		}
		src, err := os.ReadFile(file)
		if err != nil {
			return err
		}
		tree := parser.Parse(src, nil)
		class := newObfuscatedClass(tree, src)
		if class == nil {
			tree.Close()
			return nil
		}
		classes[class.name] = class
		return nil
	})
	if os.IsNotExist(err) {
		return nil, nil
	}
	return classes, err
}

func newObfuscatedClass(tree *sitter.Tree, src []byte) *obfuscatedClass {
	root := tree.RootNode()
	var decl *sitter.Node
	for i := uint(0); i < root.NamedChildCount(); i++ {
		if child := root.NamedChild(i); child.Kind() == "class_declaration" || child.Kind() == "enum_declaration" {
			decl = child
			break
		}
	}
	if decl == nil {
		return nil
	}
	class := &obfuscatedClass{
		name: decl.ChildByFieldName("name").Utf8Text(src),
		src:  src,
		tree: tree,
		decl: decl,
	}
	if superclass := decl.ChildByFieldName("superclass"); superclass != nil && superclass.NamedChildCount() > 0 {
		class.parent = superclass.NamedChild(0).Utf8Text(src)
	}
	if interfaces := decl.ChildByFieldName("interfaces"); interfaces != nil {
		class.deserializer = strings.Contains(interfaces.Utf8Text(src), "TLDeserializer")
	}
	for i := uint(0); i < decl.NamedChildCount(); i++ {
		if modifiers := decl.NamedChild(i); modifiers.Kind() == "modifiers" {
			class.abstract = strings.Contains(modifiers.Utf8Text(src), "abstract")
		}
	}
	if decl.Kind() == "enum_declaration" {
		class.readConstants()
	}
	class.selector = class.readSelector()
	var labels []string
	for _, method := range class.methods() {
		name := method.ChildByFieldName("name").Utf8Text(src)
		if body := method.ChildByFieldName("body"); body != nil {
			for _, group := range class.switchGroups(body) {
				if group.label != "default" && !slices.Contains(labels, group.label) {
					labels = append(labels, group.label)
				}
			}
		}
		switch {
		case name == "getName":
			class.readNames(method)
		case isDeserializerMethod(method, src):
			class.deserializes = name
		case class.deserializer && name == "deserialize":
			class.elements = class.switchReturns(method)
		}
	}
	class.expandCases(append(labels, "default"))
	return class
}

func (class *obfuscatedClass) expandCases(labels []string) {
	if len(class.cases) == 0 {
		return
	}
	names := make(map[string]string, len(class.cases))
	for _, item := range class.cases {
		names[item.label] = item.tlName
	}
	class.cases = class.cases[:0]
	seen := make(map[string]bool)
	for _, label := range labels {
		name, ok := names[label]
		if !ok {
			name = names["default"]
		}
		if name != "" && !seen[name] {
			seen[name] = true
			class.cases = append(class.cases, obfuscatedCase{label: label, tlName: name})
		}
	}
}

func groupFor(groups []switchGroup, label string) *switchGroup {
	var fallback *switchGroup
	for i := range groups {
		switch groups[i].label {
		case label:
			return &groups[i]
		case "default":
			fallback = &groups[i]
		}
	}
	return fallback
}

func (class *obfuscatedClass) readConstants() {
	body := class.decl.ChildByFieldName("body")
	for i := uint(0); i < body.NamedChildCount(); i++ {
		constant := body.NamedChild(i)
		if constant.Kind() != "enum_constant" {
			continue
		}
		args := constant.ChildByFieldName("arguments")
		if args == nil || args.NamedChildCount() != 1 {
			continue
		}
		class.constants = append(class.constants, enumConstant{
			name: constant.ChildByFieldName("name").Utf8Text(class.src),
			id:   args.NamedChild(0).Utf8Text(class.src),
		})
	}
}

func (class *obfuscatedClass) methods() []*sitter.Node {
	var methods []*sitter.Node
	var collect func(body *sitter.Node)
	collect = func(body *sitter.Node) {
		for i := uint(0); i < body.NamedChildCount(); i++ {
			switch child := body.NamedChild(i); child.Kind() {
			case "method_declaration":
				methods = append(methods, child)
			case "enum_body_declarations":
				collect(child)
			}
		}
	}
	collect(class.decl.ChildByFieldName("body"))
	return methods
}

func (class *obfuscatedClass) readNames(method *sitter.Node) {
	body := method.ChildByFieldName("body")
	if body == nil {
		return
	}
	if groups := class.switchGroups(body); groups != nil {
		for _, group := range groups {
			if name := returnedString(group.statements, class.src); name != "" {
				class.cases = append(class.cases, obfuscatedCase{label: group.label, tlName: name})
			}
		}
		return
	}
	class.tlName = returnedString(body, class.src)
}

func returnedString(node *sitter.Node, src []byte) string {
	var found string
	walkNodes(node, func(n *sitter.Node) bool {
		if found != "" {
			return false
		}
		if n.Kind() == "return_statement" && n.NamedChildCount() == 1 && n.NamedChild(0).Kind() == "string_literal" {
			found = stringLiteral(n.NamedChild(0), src)
			return false
		}
		return true
	})
	return found
}

func stringLiteral(node *sitter.Node, src []byte) string {
	return strings.Trim(node.Utf8Text(src), `"`)
}

func isDeserializerMethod(method *sitter.Node, src []byte) bool {
	modifiers := ""
	for i := uint(0); i < method.NamedChildCount(); i++ {
		if child := method.NamedChild(i); child.Kind() == "modifiers" {
			modifiers = child.Utf8Text(src)
		}
	}
	if !strings.Contains(modifiers, "static") {
		return false
	}
	params := method.ChildByFieldName("parameters")
	if params == nil {
		return false
	}
	var kinds []string
	for i := uint(0); i < params.NamedChildCount(); i++ {
		if kind := params.NamedChild(i).ChildByFieldName("type"); kind != nil {
			kinds = append(kinds, kind.Utf8Text(src))
		}
	}
	return slices.Equal(kinds, []string{"InputSerializedData", "int", "boolean"})
}

type switchGroup struct {
	label      string
	statements *sitter.Node
}

func (class *obfuscatedClass) readSelector() string {
	body := class.decl.ChildByFieldName("body")
	if body == nil {
		return ""
	}
	for i := uint(0); i < body.NamedChildCount(); i++ {
		member := body.NamedChild(i)
		if member.Kind() != "constructor_declaration" {
			continue
		}
		params := member.ChildByFieldName("parameters")
		if params == nil || params.NamedChildCount() != 1 {
			continue
		}
		param := params.NamedChild(0).ChildByFieldName("name")
		if param == nil {
			continue
		}
		selector := ""
		walkNodes(member.ChildByFieldName("body"), func(n *sitter.Node) bool {
			if selector != "" {
				return false
			}
			if n.Kind() != "assignment_expression" {
				return true
			}
			left, right := n.ChildByFieldName("left"), n.ChildByFieldName("right")
			if left != nil && right != nil && left.Kind() == "field_access" && right.Utf8Text(class.src) == param.Utf8Text(class.src) {
				selector = left.Utf8Text(class.src)
			}
			return false
		})
		if selector != "" {
			return selector
		}
	}
	return ""
}

func (class *obfuscatedClass) switchGroups(body *sitter.Node) []switchGroup {
	if class.selector == "" {
		return nil
	}
	src := class.src
	var groups []switchGroup
	walkNodes(body, func(n *sitter.Node) bool {
		if groups != nil {
			return false
		}
		if n.Kind() != "switch_expression" {
			return true
		}
		condition := n.ChildByFieldName("condition")
		if condition == nil || strings.Trim(condition.Utf8Text(src), "() ") != class.selector {
			return true
		}
		block := n.ChildByFieldName("body")
		groups = []switchGroup{}
		for i := uint(0); i < block.NamedChildCount(); i++ {
			group := block.NamedChild(i)
			if group.Kind() != "switch_block_statement_group" {
				continue
			}
			for j := uint(0); j < group.NamedChildCount(); j++ {
				if label := group.NamedChild(j); label.Kind() == "switch_label" {
					groups = append(groups, switchGroup{label: switchLabel(label, src), statements: group})
				}
			}
		}
		return false
	})
	return groups
}

func switchLabel(label *sitter.Node, src []byte) string {
	if label.NamedChildCount() == 0 {
		return "default"
	}
	return label.NamedChild(0).Utf8Text(src)
}

func (class *obfuscatedClass) switchReturns(method *sitter.Node) map[string]*sitter.Node {
	body := method.ChildByFieldName("body")
	if body == nil {
		return nil
	}
	returns := make(map[string]*sitter.Node)
	groups := class.switchGroups(body)
	if groups == nil {
		if expr := lastReturn(body); expr != nil {
			returns[""] = expr
		}
		return returns
	}
	for _, group := range groups {
		if expr := lastReturn(group.statements); expr != nil {
			returns[group.label] = expr
		}
	}
	return returns
}

func lastReturn(node *sitter.Node) *sitter.Node {
	var found *sitter.Node
	walkNodes(node, func(n *sitter.Node) bool {
		if n.Kind() == "return_statement" && n.NamedChildCount() == 1 {
			found = n.NamedChild(0)
		}
		return true
	})
	return found
}

func walkNodes(node *sitter.Node, visit func(*sitter.Node) bool) {
	if node == nil || !visit(node) {
		return
	}
	for i := uint(0); i < node.ChildCount(); i++ {
		walkNodes(node.Child(i), visit)
	}
}
