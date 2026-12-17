package spark

import (
	"fmt"
	"reflect"
	"sort"

	"github.com/maruel/natural"
	"github.com/nanoteck137/pyrin"
)

type typeNameLookup func(ty any) (string, error)

func CreateAPISpec(router *Router, fieldNameFilter NameFilter) (APISpec, error) {
	res := APISpec{
		Version: APISpecVersion1,
	}

	if err := validateRouteMetadata(router); err != nil {
		return APISpec{}, err
	}

	resolver := NewResolver()
	typeRegistry := NewTypeRegistry()

	if err := registerRouteTypes(router, typeRegistry); err != nil {
		return APISpec{}, err
	}

	decls, err := typeRegistry.GetStructDecls()
	if err != nil {
		return APISpec{}, err
	}

	if err := validateFieldNames(decls, fieldNameFilter); err != nil {
		return APISpec{}, err
	}

	for _, decl := range decls {
		resolver.AddStructDecl(decl)
	}

	getTypeName := newTypeNameLookup(typeRegistry, resolver)

	for _, route := range router.Routes {
		endpoint, err := buildEndpoint(route, getTypeName)
		if err != nil {
			return APISpec{}, err
		}
		res.Endpoints = append(res.Endpoints, endpoint)
	}

	structs, err := buildStructTypes(resolver)
	if err != nil {
		return APISpec{}, err
	}
	res.Structures = structs

	sort.SliceStable(res.Structures, func(i, j int) bool {
		return natural.Less(res.Structures[i].Name, res.Structures[j].Name)
	})

	sort.SliceStable(res.Endpoints, func(i, j int) bool {
		return natural.Less(res.Endpoints[i].Name, res.Endpoints[j].Name)
	})

	if err := res.Validate(); err != nil {
		return APISpec{}, err
	}

	return res, nil
}

func registerRouteTypes(router *Router, registry *TypeRegistry) error {
	for _, route := range router.Routes {
		switch route := route.(type) {
		case ApiRoute:
			if err := registry.Register(route.ResponseType); err != nil {
				return err
			}
			if err := registry.Register(route.BodyType); err != nil {
				return err
			}
			if err := registerBindingTypes(
				registry,
				route.QueryType,
				route.ParamsType,
				route.HeadersType,
			); err != nil {
				return err
			}
		case FormApiRoute:
			if err := registry.Register(route.ResponseType); err != nil {
				return err
			}
			if err := registry.Register(route.Spec.BodyType); err != nil {
				return err
			}
			if err := registry.Register(route.Spec.FieldsType); err != nil {
				return err
			}
			if err := registerBindingTypes(
				registry,
				route.QueryType,
				route.ParamsType,
				route.HeadersType,
			); err != nil {
				return err
			}
		case NormalRoute:
			if err := registerBindingTypes(
				registry,
				route.QueryType,
				route.ParamsType,
				route.HeadersType,
			); err != nil {
				return err
			}
		case SSERoute:
			if err := registerBindingTypes(
				registry,
				route.QueryType,
				route.ParamsType,
				route.HeadersType,
			); err != nil {
				return err
			}
		default:
			return fmt.Errorf("unimplemented route type: %T", route)
		}
	}
	return nil
}

func registerBindingTypes(
	registry *TypeRegistry,
	queryType, paramsType, headersType any,
) error {
	for _, ty := range []any{queryType, paramsType, headersType} {
		if err := registry.Register(ty); err != nil {
			return err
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
	registry *TypeRegistry,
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

		queryType, err := getTypeName(route.QueryType)
		if err != nil {
			return Endpoint{}, err
		}

		paramsType, err := getTypeName(route.ParamsType)
		if err != nil {
			return Endpoint{}, err
		}

		headersType, err := getTypeName(route.HeadersType)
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
			Query:    queryType,
			Params:   paramsType,
			Headers:  headersType,
			Errors:   errorTypeStrings(route.ErrorTypes),
			Tags:     route.Tags,
			Security: route.Security,
			Status:   route.Status,
			Raw:      route.Raw,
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

		fieldsType, err := getTypeName(route.Spec.FieldsType)
		if err != nil {
			return Endpoint{}, err
		}

		queryType, err := getTypeName(route.QueryType)
		if err != nil {
			return Endpoint{}, err
		}

		paramsType, err := getTypeName(route.ParamsType)
		if err != nil {
			return Endpoint{}, err
		}

		headersType, err := getTypeName(route.HeadersType)
		if err != nil {
			return Endpoint{}, err
		}

		var files map[string]FormFileConstraint
		if len(route.Spec.Files) > 0 {
			files = make(map[string]FormFileConstraint, len(route.Spec.Files))
			for name, spec := range route.Spec.Files {
				files[name] = FormFileConstraint{
					MinCount: spec.NumExpected,
					MaxCount: spec.MaxCount,
					MaxSize:  spec.MaxSize,
				}
			}
		}

		return Endpoint{
			Type:      EndpointTypeForm,
			Name:      route.Name,
			Method:    route.Method,
			Path:      route.Path,
			Response:  responseType,
			Body:      bodyType,
			Fields:    fieldsType,
			BodyField: route.Spec.BodyField,
			Files:     files,
			Query:     queryType,
			Params:    paramsType,
			Headers:   headersType,
			Errors:    errorTypeStrings(route.ErrorTypes),
			Tags:      route.Tags,
			Security:  route.Security,
			Status:    route.Status,
			Raw:       route.Raw,
		}, nil
	case NormalRoute:
		queryType, err := getTypeName(route.QueryType)
		if err != nil {
			return Endpoint{}, err
		}

		paramsType, err := getTypeName(route.ParamsType)
		if err != nil {
			return Endpoint{}, err
		}

		headersType, err := getTypeName(route.HeadersType)
		if err != nil {
			return Endpoint{}, err
		}

		return Endpoint{
			Type:       EndpointTypeNormal,
			Name:       route.Name,
			Method:     route.Method,
			Path:       route.Path,
			Query:      queryType,
			Params:     paramsType,
			Headers:    headersType,
			Errors:     errorTypeStrings(route.ErrorTypes),
			Tags:       route.Tags,
			Security:   route.Security,
			Status:     route.Status,
			Raw:        route.Raw,
			SkipClient: route.SkipClient,
		}, nil
	case SSERoute:
		queryType, err := getTypeName(route.QueryType)
		if err != nil {
			return Endpoint{}, err
		}

		paramsType, err := getTypeName(route.ParamsType)
		if err != nil {
			return Endpoint{}, err
		}

		headersType, err := getTypeName(route.HeadersType)
		if err != nil {
			return Endpoint{}, err
		}

		return Endpoint{
			Type:       EndpointTypeSSE,
			Name:       route.Name,
			Method:     route.Method,
			Path:       route.Path,
			Query:      queryType,
			Params:     paramsType,
			Headers:    headersType,
			Errors:     errorTypeStrings(route.ErrorTypes),
			Tags:       route.Tags,
			Security:   route.Security,
			Raw:        "text/event-stream",
			SkipClient: route.SkipClient,
		}, nil
	default:
		panic(fmt.Sprintf("unimplemented route type: %T", route))
	}
}

func errorTypeStrings(types []pyrin.ErrorType) []string {
	if len(types) == 0 {
		return nil
	}
	res := make([]string, len(types))
	for i, errorType := range types {
		res[i] = string(errorType)
	}
	return res
}

func buildStructTypes(resolver *Resolver) ([]StructType, error) {
	var res []StructType
	for _, st := range resolver.Symbols {
		if st.State != SymbolResolved {
			continue
		}

		rs := st.ResolvedStruct
		fields := make([]StructField, 0, len(rs.Fields))

		for _, f := range rs.Fields {
			s, err := fieldTypeToString(f.Type)
			if err != nil {
				return nil, err
			}

			fields = append(fields, StructField{
				Name:      f.Name,
				Type:      s,
				OmitEmpty: f.OmitEmpty,
				Query:     f.Query,
				Path:      f.Path,
				Header:    f.Header,
				Form:      f.Form,
			})
		}

		res = append(res, StructType{
			Name:   st.Name,
			Fields: fields,
		})
	}

	return res, nil
}
