package shared

import (
	"bytes"
	"fmt"
	"os"
	"regexp"
	"slices"
	"strings"

	"github.com/MRiabov/CAD-QA/generator/internal/iocontracts"
	"gopkg.in/yaml.v3"
)

// promptTemplateFile is the prompts.yaml document.
type promptTemplateFile struct {
	SchemaVersion int                            `yaml:"schema_version"`
	Version       string                         `yaml:"version"`
	Namespaces    map[string]promptNamespaceFile `yaml:"namespaces"`
}

type promptNamespaceFile struct {
	Labels    map[string]map[string]string   `yaml:"labels"`
	Templates map[string]promptTemplateFile_ `yaml:"templates"`
}

type promptTemplateFile_ struct {
	Variants     []string          `yaml:"variants"`
	Placeholders map[string]string `yaml:"placeholders"`
}

var placeholderPattern = regexp.MustCompile(`\{\{([a-zA-Z0-9_.]+)\}\}`)

var placeholderForms = map[string]bool{
	"text": true, "number": true, "integer": true, "boolean": true,
	"coordinate": true, "reference": true, "list": true,
	"numbered_list": true, "code": true,
}

// requiredDatasetTemplates is the P0 template ID set. A missing ID is a
// validation error, so a partial file cannot ship.
var requiredDatasetTemplates = []string{
	"dataset.prompt_shell",
	"dataset.prompt_shell.region_material_convention",
	"dataset.prompt_shell.workplane_convention",
	"dataset.prompt_shell.face_angle_convention",
	"dataset.prompt_shell.material_volume_sign",
	"dataset.prompt_shell.seam_convention",
	"dataset.prompt_shell.answer_equivalent_convention",
	"dataset.question.identity",
	"dataset.question.volume",
	"dataset.question.area",
	"dataset.question.length",
	"dataset.question.distance",
	"dataset.question.angle",
	"dataset.question.count",
	"dataset.question.membership",
	"dataset.question.position",
	"dataset.question.extent",
	"dataset.question.material_change",
	"dataset.question.topology_change",
	"dataset.clue.property.threshold",
	"dataset.clue.property.face_surface_kind",
	"dataset.clue.property.direction",
	"dataset.clue.property.position",
	"dataset.clue.property.range",
	"dataset.clue.relation",
	"dataset.clue.relation.angle",
	"dataset.clue.comparison",
	"dataset.clue.provenance.operation",
	"dataset.clue.provenance.profile",
	"dataset.provenance.operation_label",
	"dataset.provenance.profile_label",
	"dataset.choice.description",
	"dataset.choice.fact.categorical.face_surface_kind",
	"dataset.choice.fact.categorical.position",
	"dataset.choice.fact.property.threshold",
	"dataset.choice.fact.property.range",
	"dataset.choice.fact.property.direction",
	"dataset.choice.fact.comparison",
	"dataset.choice.fact.relation",
	"dataset.choice.fact.relation.angle",
	"dataset.choice.fact.provenance.operation",
	"dataset.choice.fact.provenance.profile",
}

// LoadPromptTemplates reads and validates prompts.yaml.
func LoadPromptTemplates(path string) (iocontracts.PromptTemplateSet, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return iocontracts.PromptTemplateSet{}, fmt.Errorf("read prompts %s: %w", path, err)
	}
	decoder := yaml.NewDecoder(bytes.NewReader(data))
	decoder.KnownFields(true)
	var document promptTemplateFile
	if err := decoder.Decode(&document); err != nil {
		return iocontracts.PromptTemplateSet{}, fmt.Errorf("decode prompts %s: %w", path, err)
	}
	set, err := document.validate()
	if err != nil {
		return iocontracts.PromptTemplateSet{}, fmt.Errorf("validate prompts %s: %w", path, err)
	}
	set.FileSHA256 = SHA256Bytes(data)
	return set, nil
}

func (f promptTemplateFile) validate() (iocontracts.PromptTemplateSet, error) {
	if f.SchemaVersion < 1 {
		return iocontracts.PromptTemplateSet{}, fmt.Errorf("schema_version is %d, minimum is 1", f.SchemaVersion)
	}
	if strings.TrimSpace(f.Version) == "" {
		return iocontracts.PromptTemplateSet{}, fmt.Errorf("version is empty")
	}
	if len(f.Namespaces) != 1 {
		return iocontracts.PromptTemplateSet{}, fmt.Errorf("namespaces has %d entries, want exactly dataset", len(f.Namespaces))
	}
	namespace, ok := f.Namespaces["dataset"]
	if !ok {
		return iocontracts.PromptTemplateSet{}, fmt.Errorf("namespaces must contain dataset")
	}
	result := iocontracts.PromptTemplateSet{
		Version:    f.Version,
		Namespaces: map[string]iocontracts.PromptNamespace{},
	}
	templates := map[string]iocontracts.PromptTemplate{}
	for id, template := range namespace.Templates {
		if !strings.HasPrefix(id, "dataset.") {
			return iocontracts.PromptTemplateSet{}, fmt.Errorf("template %q does not start with its namespace", id)
		}
		converted, err := validateTemplate(id, template, namespace.Labels)
		if err != nil {
			return iocontracts.PromptTemplateSet{}, err
		}
		templates[id] = converted
	}
	for _, required := range requiredDatasetTemplates {
		if _, ok := templates[required]; !ok {
			return iocontracts.PromptTemplateSet{}, fmt.Errorf("required template %q is missing", required)
		}
	}
	for table, labels := range namespace.Labels {
		if len(labels) == 0 {
			return iocontracts.PromptTemplateSet{}, fmt.Errorf("label table %q is empty", table)
		}
		for key, label := range labels {
			if strings.TrimSpace(key) == "" || strings.TrimSpace(label) == "" {
				return iocontracts.PromptTemplateSet{}, fmt.Errorf("label table %q has an empty key or label", table)
			}
		}
	}
	result.Namespaces["dataset"] = iocontracts.PromptNamespace{
		Labels:    namespace.Labels,
		Templates: templates,
	}
	return result, nil
}

func validateTemplate(
	id string,
	template promptTemplateFile_,
	labels map[string]map[string]string,
) (iocontracts.PromptTemplate, error) {
	if len(template.Variants) == 0 {
		return iocontracts.PromptTemplate{}, fmt.Errorf("template %q has no variants", id)
	}
	declared := map[string]iocontracts.PlaceholderForm{}
	for name, form := range template.Placeholders {
		if _, ok := placeholderForms[form]; ok {
			declared[name] = iocontracts.PlaceholderForm(form)
			continue
		}
		if strings.HasPrefix(form, "label.") {
			table := strings.TrimPrefix(form, "label.")
			if _, ok := labels[table]; !ok {
				return iocontracts.PromptTemplate{}, fmt.Errorf("template %q placeholder %q names missing label table %q", id, name, table)
			}
			declared[name] = iocontracts.PlaceholderForm(form)
			continue
		}
		return iocontracts.PromptTemplate{}, fmt.Errorf("template %q placeholder %q has unknown form %q", id, name, form)
	}

	var firstUsed []string
	for index, variant := range template.Variants {
		if strings.TrimSpace(variant) == "" {
			return iocontracts.PromptTemplate{}, fmt.Errorf("template %q variant %d is empty", id, index)
		}
		if err := checkBraces(variant); err != nil {
			return iocontracts.PromptTemplate{}, fmt.Errorf("template %q variant %d: %w", id, index, err)
		}
		used := usedPlaceholders(variant)
		for _, name := range used {
			if _, ok := declared[name]; !ok {
				return iocontracts.PromptTemplate{}, fmt.Errorf("template %q variant %d uses undeclared placeholder %q", id, index, name)
			}
		}
		for name := range declared {
			if !slices.Contains(used, name) {
				return iocontracts.PromptTemplate{}, fmt.Errorf("template %q variant %d does not use declared placeholder %q", id, index, name)
			}
		}
		if index == 0 {
			firstUsed = used
			continue
		}
		if !slices.Equal(firstUsed, used) {
			return iocontracts.PromptTemplate{}, fmt.Errorf("template %q variants use different placeholders", id)
		}
	}
	for name := range declared {
		if !slices.Contains(firstUsed, name) {
			return iocontracts.PromptTemplate{}, fmt.Errorf("template %q declares unused placeholder %q", id, name)
		}
	}
	return iocontracts.PromptTemplate{Variants: template.Variants, Placeholders: declared}, nil
}

func usedPlaceholders(variant string) []string {
	matches := placeholderPattern.FindAllStringSubmatch(variant, -1)
	used := make([]string, 0, len(matches))
	for _, match := range matches {
		if !slices.Contains(used, match[1]) {
			used = append(used, match[1])
		}
	}
	slices.Sort(used)
	return used
}

func checkBraces(variant string) error {
	stripped := placeholderPattern.ReplaceAllString(variant, "")
	if strings.Contains(stripped, "{{") || strings.Contains(stripped, "}}") {
		return fmt.Errorf("malformed placeholder braces")
	}
	return nil
}
