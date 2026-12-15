package Utility

import (
	"OBPkg/Config"
	"bytes"
	"encoding/base64"
	"errors"
	"fmt"
	"net/smtp"
	"strings"
)

func EmailSendConfirmation(target string, token string, expiry string) error {
	subject := "HSRoutes 账户激活验证 / Account Activation"
	body := EmailTplCache.Render("confirmation", map[string]string{
		"{{token}}":  token,
		"{{expiry}}": expiry,
	})
	if body == "" {
		return fmt.Errorf("email template 'confirmation' not found or empty")
	}
	return send(target, subject, body)
}

func EmailSendFileUpdate(target string, validated bool, fileID uint, pkgID uint, pkgName string, reason string) error {
	result := "退回"
	resultEn := "Rejected"
	if validated {
		result = "通过"
		resultEn = "Approved"
	}
	if reason == "" {
		reason = "N/A"
	}

	subject := fmt.Sprintf("HSRoutes 作品文件%s / File %s", result, resultEn)
	body := EmailTplCache.Render("file_update", map[string]string{
		"{{subject}}":  subject,
		"{{result}}":   result,
		"{{resultEn}}": resultEn,
		"{{fileID}}":   fmt.Sprintf("%d", fileID),
		"{{pkgID}}":    fmt.Sprintf("%d", pkgID),
		"{{pkgName}}":  pkgName,
		"{{reason}}":   reason,
	})
	if body == "" {
		return fmt.Errorf("email template 'file_update' not found or empty")
	}
	return send(target, subject, body)
}

type loginAuth struct {
	username, password string
}

// LoginAuth is used for smtp login auth
func LoginAuth(username, password string) smtp.Auth {
	return &loginAuth{username, password}
}

func (a *loginAuth) Start(server *smtp.ServerInfo) (string, []byte, error) {
	return "LOGIN", []byte(a.username), nil
}

func (a *loginAuth) Next(fromServer []byte, more bool) ([]byte, error) {
	if more {
		switch string(fromServer) {
		case "Username:":
			return []byte(a.username), nil
		case "Password:":
			return []byte(a.password), nil
		default:
			return nil, errors.New("Unknown from server")
		}
	}
	return nil, nil
}

func add76crlf(msg string) string {
	var buffer bytes.Buffer
	for k, c := range strings.Split(msg, "") {
		buffer.WriteString(c)
		if k%76 == 75 {
			buffer.WriteString("\r\n")
		}
	}
	return buffer.String()
}

func utf8Split(utf8string string, length int) []string {
	resultString := []string{}
	var buffer bytes.Buffer
	for k, c := range strings.Split(utf8string, "") {
		buffer.WriteString(c)
		if k%length == length-1 {
			resultString = append(resultString, buffer.String())
			buffer.Reset()
		}
	}
	if buffer.Len() > 0 {
		resultString = append(resultString, buffer.String())
	}
	return resultString
}

func encodeSubject(subject string) string {
	var buffer bytes.Buffer
	buffer.WriteString("Subject:")
	for _, line := range utf8Split(subject, 13) {
		buffer.WriteString(" =?utf-8?B?")
		buffer.WriteString(base64.StdEncoding.EncodeToString([]byte(line)))
		buffer.WriteString("?=\r\n")
	}
	return buffer.String()
}

func send(target string, subject string, body string) error {
	auth := LoginAuth(
		Config.CurrentConfig.SMTP.Username,
		Config.CurrentConfig.SMTP.Password)

	var header bytes.Buffer
	header.WriteString("From: " + Config.CurrentConfig.SMTP.Sender + "\r\n")
	header.WriteString("To: " + target + "\r\n")
	header.WriteString(encodeSubject(subject))
	header.WriteString("MIME-Version: 1.0\r\n")
	header.WriteString("Content-Type: text/html; charset=\"utf-8\"\r\n")

	var message bytes.Buffer
	message = header
	message.WriteString("\r\n")
	message.WriteString(body)

	fmt.Println(message.String())
	err := smtp.SendMail(Config.CurrentConfig.SMTP.Host, auth,
		Config.CurrentConfig.SMTP.Username, []string{target}, []byte(message.String()))
	return err
}
