package spark

import (
	"fmt"
	"reflect"
	"sort"

	"github.com/maruel/natural"
)

type typeNameLookup func(ty any) (string, error)

func CreateServerDef(router *Router, fieldNameFilter NameFilter) (ServerDef, error) {
	res := ServerDef{
		Version: ServerDefVersion1,
	}

	resolver := NewResolver()
	structRegistry := NewStructRegistry()

	if err := registerRouteTypes(router, structRegistry); err != nil {
		return ServerDef{}, err
	}

	decls, err := structRegistry.GetStructDecls()
	if err != nil {
		return ServerDef{}, err
	}

	if err := validateFieldNames(decls, fieldNameFilter); err != nil {
		return ServerDef{}, err
	}

	for _, decl := range decls {
		resolver.AddStructDecl(decl)
	}

	getTypeName := newTypeNameLookup(structRegistry, resolver)

	for _, route := range router.Routes {
		endpoint, err := buildEndpoint(route, getTypeName)
		if err != nil {
			return ServerDef{}, err
		}
		res.Endpoints = append(res.Endpoints, endpoint)
	}

	structs, err := buildStructDefs(resolver)
	if err != nil {
		return ServerDef{}, err
	}
	res.Structures = structs

	sort.SliceStable(res.Structures, func(i, j int) bool {
		return natural.Less(res.Structures[i].Name, res.Structures[j].Name)
	})

	sort.SliceStable(res.Endpoints, func(i, j int) bool {
		return natural.Less(res.Endpoints[i].Name, res.Endpoints[j].Name)
	})

	return res, nil
}

func registerRouteTypes(router *Router, registry *StructRegistry) error {
	for _, route := range router.Routes {
		switch route := route.(type) {
		case ApiRoute:
			if err := registry.Register(route.ResponseType); err != nil {
				return err
			}
			if err := registry.Register(route.BodyType); err != nil {
				return err
			}
		case FormApiRoute:
			if err := registry.Register(route.ResponseType); err != nil {
				return err
			}
			if err := registry.Register(route.Spec.BodyType); err != nil {
				return err
			}
		case NormalRoute:
		default:
			return fmt.Errorf("unimplemented route type: %T", route)
		}
	}
	return nil
}

func validateFieldNames(decls []StructDecl, fieldNameFilter NameFilter) error {
	for _, decl := range decls {
		for _, field := range decl.Fields {
			if fieldNameFilter[field.Name] {
				return fmt.Errorf(
					"%s uses banned field name: %s",
					decl.Name,
					field.Name,
				)
			}
		}
	}
	return nil
}

func newTypeNameLookup(
	registry *StructRegistry,
	resolver *Resolver,
) typeNameLookup {
	return func(ty any) (string, error) {
		if ty == nil {
			return "", nil
		}

		reflectedType := reflect.TypeOf(ty)
		name, err := registry.TranslateName(reflectedType)
		if err != nil {
			return "", err
		}

		if _, err := resolver.Resolve(name); err != nil {
			return "", err
		}

		return name, nil
	}
}

func buildEndpoint(route Route, getTypeName typeNameLookup) (Endpoint, error) {
	switch route := route.(type) {
	case ApiRoute:
		responseType, err := getTypeName(route.ResponseType)
		if err != nil {
			return Endpoint{}, err
		}

		bodyType, err := getTypeName(route.BodyType)
		if err != nil {
			return Endpoint{}, err
		}

		return Endpoint{
			Type:     EndpointTypeApi,
			Name:     route.Name,
			Method:   route.Method,
			Path:     route.Path,
			Response: responseType,
			Body:     bodyType,
		}, nil
	case FormApiRoute:
		responseType, err := getTypeName(route.ResponseType)
		if err != nil {
			return Endpoint{}, err
		}

		bodyType, err := getTypeName(route.Spec.BodyType)
		if err != nil {
			return Endpoint{}, err
		}

		return Endpoint{
			Type:     EndpointTypeForm,
			Name:     route.Name,
			Method:   route.Method,
			Path:     route.Path,
			Response: responseType,
			Body:     bodyType,
		}, nil
	case NormalRoute:
		return Endpoint{
			Type:   EndpointTypeNormal,
			Name:   route.Name,
			Method: route.Method,
			Path:   route.Path,
		}, nil
	default:
		panic(fmt.Sprintf("unimplemented route type: %T", route))
	}
}

func buildStructDefs(resolver *Resolver) ([]StructDef, error) {
	var res []StructDef
	for _, st := range resolver.Symbols {
		if st.State != SymbolResolved {
			continue
		}

		rs := st.ResolvedStruct
		fields := make([]StructFieldDef, 0, len(rs.Fields))

		for _, f := range rs.Fields {
			s, err := fieldTypeToString(f.Type)
			if err != nil {
				return nil, err
			}

			fields = append(fields, StructFieldDef{
				Name:      f.Name,
				Type:      s,
				OmitEmpty: f.OmitEmpty,
			})
		}

		res = append(res, StructDef{
			Name:   st.Name,
			Fields: fields,
		})
	}

	return res, nil
}
