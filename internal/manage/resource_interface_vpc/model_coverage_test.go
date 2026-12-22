package resource_interface_vpc

import (
	"encoding/json"
	"reflect"
	"strconv"
	"strings"
	"testing"

	"terraform-provider-nd/internal/manage/resource_interface_common"
)

func populateVpcTestValue(value reflect.Value) {
	switch value.Kind() {
	case reflect.Pointer:
		value.Set(reflect.New(value.Type().Elem()))
		populateVpcTestValue(value.Elem())
	case reflect.String:
		value.SetString("42")
	case reflect.Bool:
		value.SetBool(true)
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		value.SetInt(42)
	case reflect.Float32, reflect.Float64:
		value.SetFloat(42.5)
	case reflect.Struct:
		for index := 0; index < value.NumField(); index++ {
			if value.Field(index).CanSet() {
				populateVpcTestValue(value.Field(index))
			}
		}
	case reflect.Slice:
		value.Set(reflect.MakeSlice(value.Type(), 1, 1))
		populateVpcTestValue(value.Index(0))
	case reflect.Map:
		value.Set(reflect.MakeMap(value.Type()))
		key := reflect.New(value.Type().Key()).Elem()
		item := reflect.New(value.Type().Elem()).Elem()
		populateVpcTestValue(key)
		populateVpcTestValue(item)
		value.SetMapIndex(key, item)
	}
}

func alternateVpcScalarTypes(value any) any {
	switch value := value.(type) {
	case string:
		if value == "42" {
			return json.Number(value)
		}
		return value
	case float64:
		return strconv.FormatFloat(value, 'f', -1, 64)
	case bool:
		return strconv.FormatBool(value)
	case []any:
		for index, item := range value {
			value[index] = alternateVpcScalarTypes(item)
		}
	case map[string]any:
		for key, item := range value {
			value[key] = alternateVpcScalarTypes(item)
		}
	}
	return value
}

func TestVpcPolicyFieldsRoundTrip(test *testing.T) {
	policyType := reflect.TypeOf(resource_interface_common.NDFCNetworkOSPolicyValue{})
	vpcType := reflect.TypeOf(InterfacesValue{})
	commonFieldName := func(name string) string {
		if name == "ExtraConfig" {
			return "FreeformConfig"
		}
		return name
	}
	vpcFieldName := func(name string) string {
		if name == "FreeformConfig" {
			return "ExtraConfig"
		}
		return name
	}
	for index := 0; index < vpcType.NumField(); index++ {
		field := vpcType.Field(index)
		if field.PkgPath != "" || field.Name == "Mode" || field.Name == "NetworkOsType" || field.Name == "SwitchId" {
			continue
		}
		if _, ok := policyType.FieldByName(commonFieldName(field.Name)); !ok {
			test.Errorf("VPC policy field %s is missing from the common model", field.Name)
		}
	}
	for index := 0; index < policyType.NumField(); index++ {
		field := policyType.Field(index)
		modelFieldName := vpcFieldName(field.Name)
		if _, ok := vpcType.FieldByName(modelFieldName); !ok {
			continue
		}
		test.Run(modelFieldName, func(test *testing.T) {
			entry := vpcTestEntry("serial", "trunk", "trunkVpcHost")
			value := reflect.ValueOf(&entry.ConfigData.NetworkOS.Policy).Elem().FieldByName(field.Name)
			populateVpcTestValue(value)
			want := value.Interface()
			data := &resource_interface_common.NDFCInterfaceCommonModel{
				FabricName: "fab", Interfaces: map[string]resource_interface_common.NDFCInterfacesValue{"po1": entry},
			}
			var model InterfaceVpcModel
			if diagnostics := model.SetModelData(data); diagnostics.HasError() {
				test.Fatal(diagnostics)
			}
			gotEntry := model.GetModelData().Interfaces["po1"]
			got := reflect.ValueOf(gotEntry.ConfigData.NetworkOS.Policy).FieldByName(field.Name).Interface()
			if !reflect.DeepEqual(got, want) {
				test.Fatalf("Terraform model round trip: got %#v, want %#v", got, want)
			}
			body, err := json.Marshal(vpcWireEntry(entry))
			if err != nil {
				test.Fatal(err)
			}
			var decoded resource_interface_common.NDFCInterfacesValue
			if err := unmarshalVPCInterfaceResponse(body, &decoded); err != nil {
				test.Fatal(err)
			}
			got = reflect.ValueOf(decoded.ConfigData.NetworkOS.Policy).FieldByName(field.Name).Interface()
			if !reflect.DeepEqual(got, want) {
				test.Fatalf("API response round trip: got %#v, want %#v", got, want)
			}
			var response map[string]any
			if err := json.Unmarshal(body, &response); err != nil {
				test.Fatal(err)
			}
			config := response["configData"].(map[string]any)
			networkOS := config["networkOS"].(map[string]any)
			policy := networkOS["policy"].(map[string]any)
			jsonName := strings.Split(field.Tag.Get("json"), ",")[0]
			policy[jsonName] = alternateVpcScalarTypes(policy[jsonName])
			body, err = json.Marshal(response)
			if err != nil {
				test.Fatal(err)
			}
			decoded = resource_interface_common.NDFCInterfacesValue{}
			if err := unmarshalVPCInterfaceResponse(body, &decoded); err != nil {
				test.Fatalf("alternate scalar response %s: %v", body, err)
			}
			got = reflect.ValueOf(decoded.ConfigData.NetworkOS.Policy).FieldByName(field.Name).Interface()
			if !reflect.DeepEqual(got, want) {
				test.Fatalf("alternate scalar response: got %#v, want %#v", got, want)
			}
		})
	}
}

func TestVpcResponseRejectsInvalidPolicyScalars(test *testing.T) {
	for _, policy := range []string{
		`{"mtu":[]}`,
		`{"mtu":{"unexpected":true}}`,
		`{"accessVlan":"not-a-number"}`,
		`{"adminState":"not-a-boolean"}`,
	} {
		test.Run(policy, func(test *testing.T) {
			response := []byte(`{"configData":{"networkOS":{"policy":` + policy + `}}}`)
			var entry resource_interface_common.NDFCInterfacesValue
			if err := unmarshalVPCInterfaceResponse(response, &entry); err == nil {
				test.Fatalf("expected invalid response to fail: %s", response)
			}
		})
	}
}
