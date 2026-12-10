package api

import (
	"os"
	"sort"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/miguellzzz72-source/tract/api/middleware"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gopkg.in/yaml.v3"
)

// TestOpenAPIDocumentsEveryRoute keeps the published contract honest.
//
// The spec was generated from this same route table once. From then on this
// test is what stops a new endpoint from shipping undocumented, and a
// documented endpoint from disappearing without the spec noticing. It is the
// same discipline the migration count and the hash chain use: a fact that
// matters is checked, not remembered.
func TestOpenAPIDocumentsEveryRoute(t *testing.T) {
	data, err := os.ReadFile("../openapi/tract.yaml")
	require.NoError(t, err, "the spec must ship with the code")

	var spec struct {
		Paths map[string]map[string]any `yaml:"paths"`
	}
	require.NoError(t, yaml.Unmarshal(data, &spec))

	documented := make(map[string]bool, len(spec.Paths))
	for path, operations := range spec.Paths {
		for method := range operations {
			documented[strings.ToUpper(method)+" "+path] = true
		}
	}

	gin.SetMode(gin.TestMode)
	apiInstance := Api{auth: middleware.NewAuthMiddleware(nil), router: gin.New()}

	actual := make(map[string]bool)
	var missing []string
	for _, route := range apiInstance.Router().Routes() {
		key := route.Method + " " + openAPIPath(route.Path)
		actual[key] = true
		if !documented[key] {
			missing = append(missing, key)
		}
	}

	var extra []string
	for key := range documented {
		if !actual[key] {
			extra = append(extra, key)
		}
	}

	sort.Strings(missing)
	sort.Strings(extra)
	assert.Empty(t, missing, "routes missing from openapi/tract.yaml")
	assert.Empty(t, extra, "openapi/tract.yaml documents routes that do not exist")
}

// openAPIPath converts gin's :param syntax to OpenAPI's {param}.
func openAPIPath(path string) string {
	parts := strings.Split(path, "/")
	for i, part := range parts {
		if strings.HasPrefix(part, ":") {
			parts[i] = "{" + strings.TrimPrefix(part, ":") + "}"
		}
	}
	return strings.Join(parts, "/")
}
