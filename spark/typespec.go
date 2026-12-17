package spark

import (
	"fmt"
	goast "go/ast"
	goparser "go/parser"
)

type Typespec interface {
	typespecType()
}

type IdentTypespec struct {
	Ident string
}

type ArrayTypespec struct {
	Element Typespec
}

type PtrTypespec struct {
	Base Typespec
}

type MapTypespec struct {
	Key   Typespec
	Value Typespec
}

func (ty *IdentTypespec) typespecType() {}
func (ty *ArrayTypespec) typespecType() {}
func (ty *PtrTypespec) typespecType()   {}
func (ty *MapTypespec) typespecType()   {}

type FieldDecl struct {
	Name      string
	Type      Typespec
	OmitEmpty bool
}

type StructDecl struct {
	Name   string
	Extend string
	Fields []*FieldDecl
}

func parseTypespecBase(ty goast.Expr) Typespec {
	switch ty := ty.(type) {
	case *goast.Ident:
		return &IdentTypespec{
			Ident: ty.Name,
		}
	case *goast.StarExpr:
		base := parseTypespecBase(ty.X)
		return &PtrTypespec{
			Base: base,
		}
	case *goast.ArrayType:
		element := parseTypespecBase(ty.Elt)
		return &ArrayTypespec{
			Element: element,
		}
	case *goast.MapType:
		key := parseTypespecBase(ty.Key)
		value := parseTypespecBase(ty.Value)

		return &MapTypespec{
			Key:   key,
			Value: value,
		}
	default:
		panic(fmt.Sprintf("parseTypespecBase: unknown type: %T", ty))
	}
}

func ParseTypespec(s string) (Typespec, error) {
	e, err := goparser.ParseExpr(s)
	if err != nil {
		return nil, err
	}

	return parseTypespecBase(e), nil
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
