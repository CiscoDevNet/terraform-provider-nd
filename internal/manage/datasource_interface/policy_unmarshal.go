// Copyright (c) 2026 Cisco Systems, Inc. and its affiliates
//
// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.
//
// SPDX-License-Identifier: MPL-2.0

package datasource_interface

import (
	"bytes"
	"encoding/json"
	"fmt"
	"reflect"
	"strconv"
	"strings"
)

func unmarshalInterfaceResponse(data []byte, target any) error {
	targetValue := reflect.ValueOf(target)
	if !targetValue.IsValid() || targetValue.Kind() != reflect.Pointer || targetValue.IsNil() {
		return fmt.Errorf("target must be a non-nil pointer")
	}
	normalized, err := normalizeInterfaceResponseFields(data, targetValue.Type().Elem())
	if err != nil {
		return fmt.Errorf("normalize interface response fields: %w", err)
	}
	if err := json.Unmarshal(normalized, target); err != nil {
		return fmt.Errorf("decode interface response: %w", err)
	}
	return nil
}

func normalizeInterfaceResponseFields(raw json.RawMessage, targetType reflect.Type) (json.RawMessage, error) {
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
		text, ok := interfacePrimitiveText(trimmed)
		if !ok {
			return raw, nil
		}
		return json.Marshal(text)
	case reflect.Bool, reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64, reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64, reflect.Float32, reflect.Float64:
		if trimmed[0] != '"' {
			return raw, nil
		}
		var text string
		if err := json.Unmarshal(trimmed, &text); err != nil {
			return raw, nil
		}
		var normalized any
		switch targetType.Kind() {
		case reflect.Bool:
			value, err := strconv.ParseBool(text)
			if err != nil {
				return raw, nil
			}
			normalized = value
		case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
			value, err := strconv.ParseInt(text, 10, targetType.Bits())
			if err != nil {
				return raw, nil
			}
			normalized = value
		case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
			value, err := strconv.ParseUint(text, 10, targetType.Bits())
			if err != nil {
				return raw, nil
			}
			normalized = value
		default:
			value, err := strconv.ParseFloat(text, targetType.Bits())
			if err != nil {
				return raw, nil
			}
			normalized = value
		}
		return json.Marshal(normalized)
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
			fieldRaw, ok := fields[name]
			if !ok {
				continue
			}
			normalized, err := normalizeInterfaceResponseFields(fieldRaw, field.Type)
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
			normalized, err := normalizeInterfaceResponseFields(value, targetType.Elem())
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
			normalized, err := normalizeInterfaceResponseFields(value, targetType.Elem())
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

func interfacePrimitiveText(raw []byte) (string, bool) {
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	var value any
	if err := decoder.Decode(&value); err != nil {
		return "", false
	}
	switch value := value.(type) {
	case json.Number:
		return value.String(), true
	case bool:
		return strconv.FormatBool(value), true
	default:
		return "", false
	}
}
