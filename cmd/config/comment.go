package config

import (
	"fmt"
	"net"

	"github.com/movsb/taoblog/modules/utils"
)

type NotificationConfig struct {
	Bark   NotificationBarkConfig   `json:"bark" yaml:"bark"`
	Mailer NotificationMailerConfig `json:"mailer" yaml:"mailer"`
}

type NotificationBarkConfig struct {
	Token string `json:"token" yaml:"token"`
}

func (NotificationBarkConfig) CanSave() {}

func (c *NotificationBarkConfig) BeforeSet(paths Segments, obj any) error {
	var new NotificationBarkConfig
	if len(paths) == 0 {
		new = obj.(NotificationBarkConfig)
	} else {
		switch paths.At(0).Key {
		case `token`:
			new.Token = obj.(string)
		}
	}

	// 随意检测一下。
	if new.Token != `` && len(new.Token) > 128 {
		return fmt.Errorf(`invalid bark token`)
	}

	return nil
}

type NotificationMailerConfig struct {
	// 服务器地址。形如：smtp.example.com:465
	Server string `json:"server" yaml:"server"`
	// SMTP 登录账号，不一定是邮件地址。
	Account string `json:"account" yaml:"account"`
	// 发件地址。留空时使用登录账号，兼容旧配置。
	From string `json:"from" yaml:"from"`
	// 密码。
	Password string `json:"password" yaml:"password"`
}

func (NotificationMailerConfig) CanSave() {}

func (c *NotificationMailerConfig) BeforeSet(paths Segments, obj any) error {
	var new NotificationMailerConfig
	if len(paths) == 0 {
		new = obj.(NotificationMailerConfig)
	} else {
		switch paths.At(0).Key {
		case `server`:
			new.Server = obj.(string)
		case `account`:
			new.Account = obj.(string)
		case `from`:
			new.From = obj.(string)
		case `password`:
			new.Password = obj.(string)
		}
	}
	if new.Server != "" {
		host, port, err := net.SplitHostPort(new.Server)
		if err != nil {
			return err
		}
		if host == "" || port == "" {
			return fmt.Errorf(`主机或者端口不正确：%q`, new.Server)
		}
	}
	if new.From != "" {
		if !utils.IsEmail(new.From) {
			return fmt.Errorf(`看起来不是正确的邮件地址：%q`, new.From)
		}
	}
	_ = new.Password
	return nil
}
