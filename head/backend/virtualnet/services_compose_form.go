package virtualnet

import (
	"bytes"
	"errors"
	"go.yaml.in/yaml/v3"
)

// PatchComposeForm edits only explicitly selected mapping entries in a source
// file. yaml.Node retains unknown fields, ordering and comments. Never turn
// rendered Docker inspect/config back into the original source.
func PatchComposeForm(files []ServiceFile, file, service string, fields map[string]string) ([]ServiceFile, error) {
	if !serviceNamePattern.MatchString(service) || len(fields) == 0 || len(fields) > 5 {
		return nil, errors.New("select one service and at least one field")
	}
	result := append([]ServiceFile{}, files...)
	size := 0
	for _, f := range files {
		size += len(f.Content)
	}
	if size > 256<<10 || len(files) > 8 {
		return nil, errors.New("configuration exceeds size limit")
	}
	index := -1
	for i, f := range result {
		if f.Path == file {
			index = i
			break
		}
	}
	if index < 0 {
		return nil, errors.New("select an original configuration file")
	}
	var doc yaml.Node
	if yaml.Unmarshal([]byte(result[index].Content), &doc) != nil || len(doc.Content) != 1 {
		return nil, errors.New("invalid Compose YAML")
	}
	root := doc.Content[0]
	services := yamlMapValue(root, "services")
	target := yamlMapValue(services, service)
	if target == nil || target.Kind != yaml.MappingNode || target.Alias != nil {
		return nil, errors.New("service must be an explicit mapping in the selected file; edit advanced YAML instead")
	}
	for key, text := range fields {
		switch key {
		case "image", "command", "ports", "volumes", "networks":
		default:
			return nil, errors.New("unsupported form field")
		}
		var value yaml.Node
		if key == "image" {
			value = yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: text}
		} else {
			if len(text) > 64<<10 || yaml.Unmarshal([]byte(text), &value) != nil || len(value.Content) != 1 {
				return nil, errors.New("invalid field YAML")
			}
			value = *value.Content[0]
			if key != "command" && value.Kind != yaml.SequenceNode && value.Kind != yaml.MappingNode && value.Tag != "!!null" {
				return nil, errors.New("ports/mounts/networks must be a YAML list or mapping")
			}
		}
		found := false
		for i := 0; i < len(target.Content); i += 2 {
			if target.Content[i].Value == key {
				value.HeadComment = target.Content[i+1].HeadComment
				value.LineComment = target.Content[i+1].LineComment
				target.Content[i+1] = &value
				found = true
				break
			}
		}
		if !found {
			target.Content = append(target.Content, &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: key}, &value)
		}
	}
	var out bytes.Buffer
	encoder := yaml.NewEncoder(&out)
	encoder.SetIndent(2)
	if encoder.Encode(&doc) != nil {
		return nil, errors.New("could not encode source YAML")
	}
	_ = encoder.Close()
	result[index].Content = out.String()
	return result, nil
}

func yamlMapValue(n *yaml.Node, key string) *yaml.Node {
	if n == nil || n.Kind != yaml.MappingNode {
		return nil
	}
	for i := 0; i+1 < len(n.Content); i += 2 {
		if n.Content[i].Value == key {
			return n.Content[i+1]
		}
	}
	return nil
}
