package config_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.yaml.in/yaml/v3"

	"github.com/tessellated-io/pickaxe/config"
)

func TestMarshalWithComments(t *testing.T) {
	type settings struct {
		Name     string `comment:"Service name"`
		Optional string `yaml:"optional,omitempty" comment:"Should be omitted"`
		Ignored  string `yaml:"-" comment:"Should be ignored"`
		Port     int    `yaml:"listen_port,omitempty" comment:"TCP port\nUse zero for automatic selection"`
	}

	input := settings{Name: "example", Port: 8080}
	data, err := config.MarshalWithComments(input, "Example configuration\nEdit before use")
	require.NoError(t, err)

	assert.Equal(t, `# Example configuration
# Edit before use
# Service name
name: example
# TCP port
# Use zero for automatic selection
listen_port: 8080
`, string(data))
}

func TestMarshalWithComments_Nested(t *testing.T) {
	type plan struct {
		Name string `yaml:"name" comment:"Chain name"`
	}
	type settings struct {
		Name    string  `yaml:"name" comment:"Service name"`
		Default *plan   `yaml:"default" comment:"Default chain"`
		Plans   []*plan `yaml:"plans" comment:"Chains to monitor"`
	}

	input := settings{
		Name:    "name: this is data, not a key",
		Default: &plan{Name: "cosmoshub"},
		Plans:   []*plan{{Name: "osmosis"}, nil, {Name: "celestia"}},
	}
	data, err := config.MarshalWithComments(&input, "")
	require.NoError(t, err)

	text := string(data)
	assert.True(t, strings.HasPrefix(text, "# Service name\nname:"))
	assert.Contains(t, text, "# Default chain\ndefault:")
	assert.Contains(t, text, "# Chains to monitor\nplans:")
	assert.Equal(t, 3, strings.Count(text, "# Chain name"))

	var decoded settings
	require.NoError(t, yaml.Unmarshal(data, &decoded))
	assert.Equal(t, input, decoded)
}

func TestMarshalWithComments_InvalidInput(t *testing.T) {
	var missing *struct{}
	for _, input := range []any{nil, missing, 42, []string{}, map[string]string{}} {
		data, err := config.MarshalWithComments(input, "")
		assert.Error(t, err, "input %T", input)
		assert.Nil(t, data)
	}
}

func TestMarshalWithComments_PreservesValues(t *testing.T) {
	type settings struct {
		Message string
		Port    int `yaml:"port" comment:"Server port"`
	}
	input := settings{Message: "example:\n  port: 80\n", Port: 443}
	data, err := config.MarshalWithComments(input, "")
	require.NoError(t, err)
	assert.Contains(t, string(data), "# Server port\nport: 443")

	var decoded settings
	require.NoError(t, yaml.Unmarshal(data, &decoded))
	assert.Equal(t, input, decoded)
}

type invalidValue struct {
	err error
}

func (v invalidValue) MarshalYAML() (any, error) {
	return nil, v.err
}

func TestMarshalWithComments_EncodingError(t *testing.T) {
	want := errors.New("cannot encode value")
	data, err := config.MarshalWithComments(invalidValue{err: want}, "")
	assert.ErrorIs(t, err, want)
	assert.Nil(t, data)
}
