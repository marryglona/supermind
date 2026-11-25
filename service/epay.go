package service

import (
	"github.com/SuperMind/supermind/setting/operation_setting"
	"github.com/SuperMind/supermind/setting/system_setting"
)

func GetCallbackAddress() string {
	if operation_setting.CustomCallbackAddress == "" {
		return system_setting.ServerAddress
	}
	return operation_setting.CustomCallbackAddress
}
