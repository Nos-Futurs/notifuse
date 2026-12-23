package notifuse_mjml

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/Notifuse/liquidgo/v5/liquid"
	"github.com/Notifuse/liquidgo/v5/liquid/tags"
)

const (
	DefaultRenderTimeout   = 5 * time.Second
	DefaultMaxTemplateSize = 100 * 1024
	DefaultMaxMemory       = 10 * 1024 * 1024
)

type SecureLiquidEngine struct {
	timeout time.Duration
	maxSize int
	env     *liquid.Environment
}

func createLiquid(escape bool) *liquid.Environment {
	bytes, score := DefaultMaxMemory, 500000
	env, err := liquid.NewEnvironment(liquid.EnvironmentConfig{Tags: tags.Standard(), OutputEscape: escape, Limits: liquid.ResourceLimitsConfig{RenderLengthLimit: &bytes, AssignScoreLimit: &bytes, RenderScoreLimit: &score}})
	if err != nil {
		panic(err)
	}
	return env
}

var htmlEnv = createLiquid(true)
var plainEnv = createLiquid(false)

func NewSecureLiquidEngine() *SecureLiquidEngine {
	return NewSecureLiquidEngineWithOptions(DefaultRenderTimeout, DefaultMaxTemplateSize)
}
func NewSecureLiquidEngineWithOptions(timeout time.Duration, maxSize int) *SecureLiquidEngine {
	return &SecureLiquidEngine{timeout, maxSize, plainEnv}
}
func (s *SecureLiquidEngine) RenderWithTimeout(content string, data map[string]interface{}) (string, error) {
	if len(content) > s.maxSize {
		return "", fmt.Errorf("template size (%d bytes) exceeds maximum allowed size (%d bytes)", len(content), s.maxSize)
	}
	ctx, cancel := context.WithTimeout(context.Background(), s.timeout)
	defer cancel()
	tmpl, err := liquid.ParseTemplate(content, &liquid.TemplateOptions{Environment: s.env})
	if err != nil {
		return "", fmt.Errorf("liquid parsing failed: %w", err)
	}
	res, err := tmpl.Render(ctx, data)
	if ctx.Err() != nil {
		return "", fmt.Errorf("liquid rendering timeout after %v: %w", s.timeout, ctx.Err())
	}
	if err != nil {
		return "", fmt.Errorf("liquid rendering failed: %w", err)
	}
	// Liquid returns nil to the output for filters with excess arguments.
	// Discard the whole render for every other recorded error.
	for _, problem := range res.Errors {
		var args *liquid.ArgumentError
		var given, expected int
		if errors.As(problem, &args) {
			if _, scanErr := fmt.Sscanf(args.GetError().Message, "wrong number of arguments (given %d, expected %d)", &given, &expected); scanErr == nil && given > expected {
				continue
			}
		}
		return "", fmt.Errorf("liquid rendering failed: %w", problem)
	}
	return res.Output, nil
}
func (s *SecureLiquidEngine) Render(content string, data map[string]interface{}) (string, error) {
	return s.RenderWithTimeout(content, data)
}
