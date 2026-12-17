package spark

import (
	"fmt"
	goast "go/ast"
	goparser "go/parser"
)

type TypeSpec interface {
	typeSpecType()
}

type IdentTypeSpec struct {
	Ident string
}

type ArrayTypeSpec struct {
	Element TypeSpec
}

type PtrTypeSpec struct {
	Base TypeSpec
}

type MapTypeSpec struct {
	Key   TypeSpec
	Value TypeSpec
}

func (ty *IdentTypeSpec) typeSpecType() {}
func (ty *ArrayTypeSpec) typeSpecType() {}
func (ty *PtrTypeSpec) typeSpecType()   {}
func (ty *MapTypeSpec) typeSpecType()   {}

type FieldDecl struct {
	Name      string
	Type      TypeSpec
	OmitEmpty bool
	Query     string
	Path      string
	Header    string
	Form      string
}

type StructDecl struct {
	Name   string
	Extend string
	Fields []*FieldDecl
}

func parseTypeSpecBase(ty goast.Expr) TypeSpec {
	switch ty := ty.(type) {
	case *goast.Ident:
		return &IdentTypeSpec{
			Ident: ty.Name,
		}
	case *goast.StarExpr:
		base := parseTypeSpecBase(ty.X)
		return &PtrTypeSpec{
			Base: base,
		}
	case *goast.ArrayType:
		element := parseTypeSpecBase(ty.Elt)
		return &ArrayTypeSpec{
			Element: element,
		}
	case *goast.MapType:
		key := parseTypeSpecBase(ty.Key)
		value := parseTypeSpecBase(ty.Value)

		return &MapTypeSpec{
			Key:   key,
			Value: value,
		}
	default:
		panic(fmt.Sprintf("parseTypeSpecBase: unknown type: %T", ty))
	}
}

func ParseTypeSpec(s string) (TypeSpec, error) {
	e, err := goparser.ParseExpr(s)
	if err != nil {
		return nil, err
	}

	return parseTypeSpecBase(e), nil
}

func fieldTypeToString(ty FieldType) (string, error) {
	switch ty := ty.(type) {
	case *FieldTypeString:
		return "string", nil
	case *FieldTypeInt:
		return "int", nil
	case *FieldTypeFloat:
		return "float", nil
	case *FieldTypeBoolean:
		return "bool", nil
	case *FieldTypeArray:
		s, err := fieldTypeToString(ty.ElementType)
		if err != nil {
			return "", err
		}
		return "[]" + s, nil
	case *FieldTypePtr:
		s, err := fieldTypeToString(ty.BaseType)
		if err != nil {
			return "", err
		}
		return "*" + s, nil
	case *FieldTypeStructRef:
		return ty.Name, nil
	case *FieldTypeMap:
		key, err := fieldTypeToString(ty.KeyType)
		if err != nil {
			return "", err
		}

		value, err := fieldTypeToString(ty.ValueType)
		if err != nil {
			return "", err
		}

		return "map[" + key + "]" + value, nil
	default:
		return "", fmt.Errorf("Unknown resolved type: %T", ty)
	}
}
