package handlers

import (
	"Brewery/internal/apperrors"
	"Brewery/internal/entities"
	"Brewery/internal/usecase"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
)

// ConfigurationService предоставляет технологу исходные правила и библиотеку функций.
type ConfigurationService interface {
	ListConfigFunctions(ctx context.Context) ([]entities.ConfigFunction, error)
	GetTemplateConstraints(ctx context.Context, templateID int64) (map[string]entities.ConstraintInput, error)
	PutConfigFunction(ctx context.Context, code string, input entities.ConfigFunctionInput) (created bool, err error)
}

// ConfigurationHandlers объединяет защищённые операции конфигурирования.
type ConfigurationHandlers interface {
	ListConfigFunctions(c *gin.Context)
	GetTemplateConstraints(c *gin.Context)
	PutConfigFunction(c *gin.Context)
}

type configurationHandlers struct {
	uc ConfigurationService
}

// NewConfigurationHandlers создаёт обработчики для технолога.
func NewConfigurationHandlers(uc ConfigurationService) ConfigurationHandlers {
	return &configurationHandlers{uc: uc}
}

func (h *configurationHandlers) GetTemplateConstraints(c *gin.Context) {
	log, ok := getLogger(c)
	if !ok {
		return
	}
	id, err := getIDParam(c, "id")
	if err != nil {
		badRequest(c, log, apperrors.CodeInvalidID, err)
		return
	}
	rules, err := h.uc.GetTemplateConstraints(c.Request.Context(), id)
	if err != nil {
		handleError(c, log, "failed to get template constraints", err)
		return
	}
	if rules == nil {
		rules = map[string]entities.ConstraintInput{}
	}
	c.JSON(http.StatusOK, gin.H{"constraints": rules})
}

// ListConfigFunctions exposes source definitions without compiled expressions.
func (h *configurationHandlers) ListConfigFunctions(c *gin.Context) {
	log, ok := getLogger(c)
	if !ok {
		return
	}
	rows, err := h.uc.ListConfigFunctions(c.Request.Context())
	if err != nil {
		handleError(c, log, "failed to list config functions", err)
		return
	}
	result := make([]gin.H, 0, len(rows))
	for _, row := range rows {
		result = append(result, gin.H{"code": row.Code, "arguments": row.Arguments, "result_type": row.ResultType, "body": row.BodySource})
	}
	c.JSON(http.StatusOK, result)
}

type configFunctionRequest struct {
	Arguments  []functionArgumentRequest `json:"arguments"`
	ResultType string                    `json:"result_type"`
	Body       string                    `json:"body"`
}

type functionArgumentRequest struct {
	Name            string          `json:"name"`
	Type            string          `json:"type"`
	EnumParameterID json.RawMessage `json:"enum_parameter_id"`
}

func (r configFunctionRequest) toInput() (entities.ConfigFunctionInput, error) {
	switch {
	case r.Arguments == nil:
		return entities.ConfigFunctionInput{}, apperrors.BadRequest("arguments must be an array", nil)
	case !validConfigValueType(r.ResultType):
		return entities.ConfigFunctionInput{}, apperrors.BadRequest("result_type must be number, string, boolean or enum", nil)
	case strings.TrimSpace(r.Body) == "":
		return entities.ConfigFunctionInput{}, apperrors.BadRequest("body must not be blank", nil)
	}

	args := make([]entities.FunctionArgument, 0, len(r.Arguments))
	for i, req := range r.Arguments {
		if strings.TrimSpace(req.Name) == "" || !validConfigValueType(req.Type) {
			return entities.ConfigFunctionInput{}, apperrors.BadRequest(fmt.Sprintf("arguments[%d] must have a name and a valid type", i), nil)
		}
		arg := entities.FunctionArgument{Name: req.Name, Type: req.Type}
		if len(req.EnumParameterID) > 0 {
			var id int64
			if err := json.Unmarshal(req.EnumParameterID, &id); req.Type != "enum" || err != nil || id <= 0 {
				msg := fmt.Sprintf("arguments[%d].enum_parameter_id must be a positive integer on an enum argument", i)
				return entities.ConfigFunctionInput{}, apperrors.BadRequest(msg, err)
			}
			arg.EnumParameterID = &id
		}
		args = append(args, arg)
	}
	return entities.ConfigFunctionInput{Arguments: args, ResultType: r.ResultType, Body: r.Body}, nil
}

func validConfigValueType(value string) bool {
	switch value {
	case "number", "string", "boolean", "enum":
		return true
	default:
		return false
	}
}

func (h *configurationHandlers) PutConfigFunction(c *gin.Context) {
	log, ok := getLogger(c)
	if !ok {
		return
	}
	code := c.Param("code")
	if strings.TrimSpace(code) == "" {
		writeError(c, http.StatusBadRequest, apperrors.CodeBadRequest, "code must not be blank")
		return
	}
	var raw json.RawMessage
	if !bindJSON(c, &raw) {
		return
	}
	var req configFunctionRequest
	if err := decodeStrictJSON(raw, &req); err != nil {
		badRequest(c, log, apperrors.CodeBadRequest, err)
		return
	}
	input, err := req.toInput()
	if err != nil {
		handleError(c, log, "invalid config function input", err)
		return
	}
	created, err := h.uc.PutConfigFunction(c.Request.Context(), code, input)
	if err != nil {
		handleError(c, log, "failed to save config function", err)
		return
	}
	if created {
		c.Status(http.StatusCreated)
		return
	}
	c.Status(http.StatusNoContent)
}

func decodeStrictJSON(raw json.RawMessage, dst any) error {
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	return decoder.Decode(dst)
}

func decodeConstraintMap(raw json.RawMessage, allowDelete bool) (map[string]*entities.ConstraintInput, error) {
	var entries map[string]json.RawMessage
	if err := json.Unmarshal(raw, &entries); err != nil || entries == nil {
		return nil, apperrors.BadRequest("constraints must be an object", err)
	}
	rules := make(map[string]*entities.ConstraintInput, len(entries))
	for code, rawRule := range entries {
		if strings.TrimSpace(code) == "" {
			return nil, apperrors.BadRequest("constraints must have a non-blank rule code", nil)
		}
		if bytes.Equal(rawRule, []byte("null")) && allowDelete {
			rules[code] = nil
			continue
		}
		var req struct {
			entities.ConstraintInput
			When json.RawMessage `json:"when"`
		}
		if err := decodeStrictJSON(rawRule, &req); err != nil {
			return nil, apperrors.BadRequest("constraints."+code+": "+err.Error(), err)
		}
		if req.When != nil {
			if err := json.Unmarshal(req.When, &req.ConstraintInput.When); err != nil || req.ConstraintInput.When == nil {
				return nil, apperrors.BadRequest("constraints."+code+".when must be a string", err)
			}
		}
		if err := usecase.ValidateConstraintInput(code, req.ConstraintInput); err != nil {
			return nil, err
		}
		rules[code] = &req.ConstraintInput
	}
	return rules, nil
}
