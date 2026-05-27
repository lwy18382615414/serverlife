package api

import (
	"encoding/json"
	"fmt"
	"net/http"
	"regexp"
	"strconv"
	"strings"
)

const apiPrefix = "/api/v1"

var pathParamPattern = regexp.MustCompile(`\{([a-zA-Z0-9_]+)\}`)

// OpenAPIHandler 返回 OpenAPI 3.0 JSON 文档。
func OpenAPIHandler(version string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, OpenAPIDocument(version))
	}
}

// OpenAPIDocument 基于 RouteDocs 生成 OpenAPI 3.0 文档。
func OpenAPIDocument(version string) map[string]any {
	if version == "" {
		version = "dev"
	}

	paths := make(map[string]any)
	for _, route := range RouteDocs() {
		path := apiPrefix + route.Path
		pathItem, _ := paths[path].(map[string]any)
		if pathItem == nil {
			pathItem = make(map[string]any)
			paths[path] = pathItem
		}
		pathItem[strings.ToLower(route.Method)] = openAPIOperation(route)
	}

	return map[string]any{
		"openapi": "3.0.3",
		"info": map[string]any{
			"title":       "ServerLite API",
			"description": "ServerLite 无状态 SSH 登录网关 API。",
			"version":     version,
		},
		"servers": []map[string]string{
			{"url": "/"},
		},
		"paths": paths,
		"components": map[string]any{
			"securitySchemes": map[string]any{
				"bearerAuth": map[string]any{
					"type":         "http",
					"scheme":       "bearer",
					"bearerFormat": "session token",
				},
				"cookieAuth": map[string]any{
					"type": "apiKey",
					"in":   "cookie",
					"name": sessionCookieName,
				},
				"csrfToken": map[string]any{
					"type":        "apiKey",
					"in":          "header",
					"name":        csrfHeaderName,
					"description": "使用 cookie 认证的写请求需要提供。",
				},
			},
		},
	}
}

func openAPIOperation(route RouteDoc) map[string]any {
	operation := map[string]any{
		"summary":     route.Summary,
		"description": routeDescription(route),
		"operationId": operationID(route),
		"tags":        []string{routeTag(route.Path)},
		"responses":   openAPIResponses(route),
	}

	if route.RequestBody != "" {
		operation["requestBody"] = map[string]any{
			"required": true,
			"content": map[string]any{
				"application/json": map[string]any{
					"schema":  map[string]string{"type": "object"},
					"example": jsonExample(route.RequestBody),
				},
			},
		}
	}

	parameters := openAPIPathParameters(route.Path)
	if requiresCSRF(route.Method) && route.Auth == "需要登录" {
		parameters = append(parameters, map[string]any{
			"name":        csrfHeaderName,
			"in":          "header",
			"required":    false,
			"description": "使用 cookie 认证时必填；Bearer token 认证可省略。",
			"schema":      map[string]string{"type": "string"},
		})
	}
	if len(parameters) > 0 {
		operation["parameters"] = parameters
	}

	if route.Auth == "需要登录" {
		if requiresCSRF(route.Method) {
			operation["security"] = []map[string][]string{
				{"cookieAuth": []string{}, "csrfToken": []string{}},
				{"bearerAuth": []string{}},
			}
		} else {
			operation["security"] = []map[string][]string{
				{"cookieAuth": []string{}},
				{"bearerAuth": []string{}},
			}
		}
	}

	return operation
}

func openAPIResponses(route RouteDoc) map[string]any {
	responses := make(map[string]any)
	successStatus := route.Success
	if successStatus == "" {
		successStatus = "200"
	}
	responses[successStatus] = openAPIJSONResponse("成功", route.Response)

	for _, item := range route.Errors {
		status := firstStatusCode(item)
		if status == "" {
			continue
		}
		responses[status] = openAPIJSONResponse(item, "")
	}

	return responses
}

func openAPIJSONResponse(description string, example string) map[string]any {
	response := map[string]any{
		"description": description,
	}
	if example != "" {
		response["content"] = map[string]any{
			"application/json": map[string]any{
				"schema":  map[string]string{"type": "object"},
				"example": jsonExample(example),
			},
		}
	}
	return response
}

func routeDescription(route RouteDoc) string {
	var parts []string
	if route.Auth != "" {
		parts = append(parts, "认证："+route.Auth)
	}
	parts = append(parts, route.Notes...)
	return strings.Join(parts, "\n\n")
}

func operationID(route RouteDoc) string {
	value := strings.ToLower(route.Method + route.Path)
	replacer := strings.NewReplacer("/", "_", "{", "", "}", "", "-", "_")
	value = replacer.Replace(value)
	value = strings.Trim(value, "_")
	if value == "" {
		return "operation"
	}
	return value
}

func routeTag(path string) string {
	parts := strings.Split(strings.Trim(path, "/"), "/")
	if len(parts) == 0 || parts[0] == "" {
		return "system"
	}
	return parts[0]
}

func openAPIPathParameters(path string) []map[string]any {
	matches := pathParamPattern.FindAllStringSubmatch(path, -1)
	parameters := make([]map[string]any, 0, len(matches))
	for _, match := range matches {
		parameters = append(parameters, map[string]any{
			"name":     match[1],
			"in":       "path",
			"required": true,
			"schema":   map[string]string{"type": "string"},
		})
	}
	return parameters
}

func firstStatusCode(value string) string {
	fields := strings.Fields(value)
	if len(fields) == 0 {
		return ""
	}
	if _, err := strconv.Atoi(fields[0]); err != nil || len(fields[0]) != 3 {
		return ""
	}
	return fields[0]
}

func jsonExample(value string) any {
	var example any
	if err := json.Unmarshal([]byte(value), &example); err == nil {
		return example
	}
	return fmt.Sprintf("%s", value)
}
