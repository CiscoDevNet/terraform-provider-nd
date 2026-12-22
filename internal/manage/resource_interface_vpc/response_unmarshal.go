// Copyright (c) 2026 Cisco Systems, Inc. and its affiliates
//
// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.
//
// SPDX-License-Identifier: MPL-2.0

package resource_interface_vpc

import (
	"bytes"
	"encoding/json"
	"fmt"
	"reflect"
	"strconv"
	"strings"

	"terraform-provider-nd/internal/manage/resource_interface_common"
)

// unmarshalVPCInterfaceResponse normalizes scalar fields whose JSON types vary
// across ND responses, then decodes the payload into the interface model.
func unmarshalVPCInterfaceResponse(data []byte, target *resource_interface_common.NDFCInterfacesValue) error {
	normalized, err := normalizeVPCResponseFields(data, reflect.TypeOf(*target))
	if err != nil {
		return fmt.Errorf("normalize VPC interface response: %w", err)
	}
	if err := json.Unmarshal(normalized, target); err != nil {
		return fmt.Errorf("decode VPC interface response: %w", err)
	}
	return nil
}

// normalizeVPCResponseFields walks a JSON value alongside its Go target type.
// It converts numeric/boolean JSON values to strings and quoted scalar values
// to numeric/boolean forms where needed; other values are left for
// encoding/json to decode and validate.
func normalizeVPCResponseFields(raw json.RawMessage, targetType reflect.Type) (json.RawMessage, error) {
	for targetType.Kind() == reflect.Pointer {
		targetType = targetType.Elem()
	}
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) {
		return raw, nil
	}

	switch targetType.Kind() {
	case reflect.String:
		if trimmed[0] == '"' {
			return raw, nil
		}
		decoder := json.NewDecoder(bytes.NewReader(trimmed))
		decoder.UseNumber()
		var value any
		if err := decoder.Decode(&value); err != nil {
			return raw, nil
		}
		switch value := value.(type) {
		case json.Number:
			return json.Marshal(value.String())
		case bool:
			return json.Marshal(strconv.FormatBool(value))
		default:
			return nil, fmt.Errorf("expected a string, number, or boolean, got %s", trimmed)
		}
	case reflect.Bool, reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64, reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64, reflect.Float32, reflect.Float64:
		if trimmed[0] != '"' {
			return raw, nil
		}
		var text string
		if err := json.Unmarshal(trimmed, &text); err != nil {
			return raw, nil
		}
		var value any
		switch targetType.Kind() {
		case reflect.Bool:
			parsed, err := strconv.ParseBool(text)
			if err != nil {
				return raw, nil
			}
			value = parsed
		case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
			parsed, err := strconv.ParseInt(text, 10, targetType.Bits())
			if err != nil {
				return raw, nil
			}
			value = parsed
		case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
			parsed, err := strconv.ParseUint(text, 10, targetType.Bits())
			if err != nil {
				return raw, nil
			}
			value = parsed
		default:
			parsed, err := strconv.ParseFloat(text, targetType.Bits())
			if err != nil {
				return raw, nil
			}
			value = parsed
		}
		return json.Marshal(value)
	case reflect.Struct:
		var fields map[string]json.RawMessage
		if err := json.Unmarshal(trimmed, &fields); err != nil {
			return raw, nil
		}
		for index := 0; index < targetType.NumField(); index++ {
			field := targetType.Field(index)
			if field.PkgPath != "" {
				continue
			}
			name := strings.Split(field.Tag.Get("json"), ",")[0]
			if name == "-" {
				continue
			}
			if name == "" {
				name = field.Name
			}
			if targetType == reflect.TypeOf(resource_interface_common.NDFCNetworkOSPolicyValue{}) {
				modelFieldName := field.Name
				if field.Name == "FreeformConfig" {
					modelFieldName = "ExtraConfig"
				}
				if _, ok := reflect.TypeOf(InterfacesValue{}).FieldByName(modelFieldName); !ok {
					delete(fields, name)
					continue
				}
			}
			fieldRaw, ok := fields[name]
			if !ok {
				continue
			}
			normalized, err := normalizeVPCResponseFields(fieldRaw, field.Type)
			if err != nil {
				return nil, fmt.Errorf("normalize field %s: %w", name, err)
			}
			fields[name] = normalized
		}
		return json.Marshal(fields)
	case reflect.Slice, reflect.Array:
		var values []json.RawMessage
		if err := json.Unmarshal(trimmed, &values); err != nil {
			return raw, nil
		}
		for index, value := range values {
			normalized, err := normalizeVPCResponseFields(value, targetType.Elem())
			if err != nil {
				return nil, fmt.Errorf("normalize list element %d: %w", index, err)
			}
			values[index] = normalized
		}
		return json.Marshal(values)
	case reflect.Map:
		var values map[string]json.RawMessage
		if err := json.Unmarshal(trimmed, &values); err != nil {
			return raw, nil
		}
		for key, value := range values {
			normalized, err := normalizeVPCResponseFields(value, targetType.Elem())
			if err != nil {
				return nil, fmt.Errorf("normalize map value %q: %w", key, err)
			}
			values[key] = normalized
		}
		return json.Marshal(values)
	default:
		return raw, nil
	}
}
