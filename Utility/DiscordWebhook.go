package Utility

import (
	"OBPkg/Config"
	"OBPkg/Model"
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"reflect"
	"strings"
	"time"

	"github.com/jinzhu/gorm"
)

// DiscordEmbedField holds information for a field in an embed
type DiscordEmbedField struct {
	Name   string `json:"name"`
	Value  string `json:"value"`
	Inline bool   `json:"inline,omitempty"`
}

// DiscordEmbedFooter holds information for the footer of an embed
type DiscordEmbedFooter struct {
	Text    string `json:"text,omitempty"`
	IconURL string `json:"icon_url,omitempty"`
}

// DiscordEmbed is the main embed object
type DiscordEmbed struct {
	Title       string              `json:"title,omitempty"`
	Description string              `json:"description,omitempty"`
	URL         string              `json:"url,omitempty"`
	Timestamp   string              `json:"timestamp,omitempty"`
	Color       int                 `json:"color,omitempty"`
	Footer      *DiscordEmbedFooter `json:"footer,omitempty"`
	Fields      []DiscordEmbedField `json:"fields,omitempty"`
}

// DiscordWebhookPayload is the payload sent to Discord
type DiscordWebhookPayload struct {
	Username  string         `json:"username,omitempty"`
	AvatarURL string         `json:"avatar_url,omitempty"`
	Content   string         `json:"content,omitempty"`
	Embeds    []DiscordEmbed `json:"embeds,omitempty"`
}

var httpClient = &http.Client{Timeout: 10 * time.Second}

var sensitiveFields = map[string]bool{
	"Password":       true,
	"Token":          true, // For RegisterRequest
	"SecretKey":      true,
	"Uploader":       true, // Struct, too complex for simple log
	"Package":        true, // Struct
	"Files":          true, // Slice of structs
	"Filter":         true, // Model.Filter struct
	"AuthMiddleware": true, // Pointer
}

var longFields = map[string]bool{
	"Description": true,
}

// FormatModelForLog takes a model struct and returns a slice of EmbedFields
// skipping sensitive, long, or zero-value gorm.Model timestamp fields.
func FormatModelForLog(model interface{}) []DiscordEmbedField {
	var fields []DiscordEmbedField
	val := reflect.ValueOf(model)
	typ := reflect.TypeOf(model)

	if val.Kind() == reflect.Ptr {
		val = val.Elem()
		typ = typ.Elem()
	}

	if val.Kind() != reflect.Struct {
		return fields // Only process structs
	}

	for i := 0; i < val.NumField(); i++ {
		field := typ.Field(i)
		value := val.Field(i)

		// Skip unexported fields
		if field.PkgPath != "" {
			continue
		}

		fieldName := field.Name

		if sensitiveFields[fieldName] {
			fields = append(fields, DiscordEmbedField{Name: fieldName, Value: "[sensitive]", Inline: true})
			continue
		}
		if longFields[fieldName] {
			fields = append(fields, DiscordEmbedField{Name: fieldName, Value: "[omitted due to length]", Inline: false})
			continue
		}

		// Handle gorm.Model specifically
		if fieldName == "Model" && value.Type().Name() == "Model" && value.Type().PkgPath() == "github.com/jinzhu/gorm" {
			gormModel := value.Interface().(gorm.Model)
			fields = append(fields, DiscordEmbedField{Name: "ID", Value: fmt.Sprintf("%d", gormModel.ID), Inline: true})
			// Optionally add CreatedAt if needed, but keeping it simple for now
			continue
		}

		// Skip zero time.Time values (like in gorm.Model if not included in Model check)
		if value.Type().String() == "time.Time" {
			if value.Interface().(time.Time).IsZero() {
				fields = append(fields, DiscordEmbedField{Name: fieldName, Value: "[not set]", Inline: true})
				continue
			}
		}

		// Skip if it is a struct type but not gorm.Model (already handled), and not a String3
		if value.Kind() == reflect.Struct && fieldName != "Model" && field.Type.Name() != "String3" {
			// Try to get ID if it is a pointer to a struct with an ID field
			if value.CanAddr() && value.Addr().CanInterface() {
				ptrInterface := value.Addr().Interface()
				if idVal, ok := getStructIDField(ptrInterface); ok {
					fields = append(fields, DiscordEmbedField{Name: fieldName + " ID", Value: idVal, Inline: true})
					continue
				}
			}
			fields = append(fields, DiscordEmbedField{Name: fieldName, Value: "[struct omitted]", Inline: true})
			continue
		}

		// Handle Model.String3 specifically for a cleaner log
		if field.Type.Name() == "String3" && field.Type.PkgPath() == "OBPkg/Model" {
			str3Val := value.Interface().(Model.String3)
			var parts []string
			if str3Val.Local != "" {
				parts = append(parts, "Local: "+str3Val.Local)
			}
			if str3Val.English != "" {
				parts = append(parts, "EN: "+str3Val.English)
			}
			if str3Val.Tag != "" {
				parts = append(parts, "Tag: "+str3Val.Tag)
			}
			fields = append(fields, DiscordEmbedField{Name: fieldName, Value: strings.Join(parts, ", "), Inline: false})
			continue
		}

		fieldValueStr := fmt.Sprintf("%v", value.Interface())
		if len(fieldValueStr) > 1000 { // Discord field value limit is 1024
			fieldValueStr = fieldValueStr[:1000] + "..."
		}

		inline := true
		if len(fieldValueStr) > 50 { // Heuristic for "longish" values
			inline = false
		}

		fields = append(fields, DiscordEmbedField{Name: fieldName, Value: fieldValueStr, Inline: inline})
	}
	return fields
}

// Helper to get ID from common model types if they are pointers
func getStructIDField(s interface{}) (string, bool) {
	val := reflect.ValueOf(s)
	if val.Kind() != reflect.Ptr || val.IsNil() {
		return "", false
	}
	elem := val.Elem()
	if elem.Kind() != reflect.Struct {
		return "", false
	}
	idField := elem.FieldByName("ID")
	if !idField.IsValid() || idField.Type().Kind() != reflect.Uint { // Assuming ID is uint
		return "", false
	}
	return fmt.Sprintf("%d", idField.Uint()), true
}

// SendDiscordWebhook sends a message payload to the specified Discord webhook URL.
func SendDiscordWebhook(webhookURL string, payload DiscordWebhookPayload) {
	if webhookURL == "" {
		// fmt.Println("Discord webhook URL is empty. Skipping.") // Optional: log this internally
		return
	}

	payloadBytes, err := json.Marshal(payload)
	if err != nil {
		fmt.Printf("Error marshalling Discord payload: %v\n", err)
		return
	}

	req, err := http.NewRequest("POST", webhookURL, bytes.NewBuffer(payloadBytes))
	if err != nil {
		fmt.Printf("Error creating Discord request: %v\n", err)
		return
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := httpClient.Do(req)
	if err != nil {
		fmt.Printf("Error sending Discord webhook: %v\n", err)
		return
	}
	defer resp.Body.Close()

	if resp.StatusCode >= 300 {
		// bodyBytes, _ := ioutil.ReadAll(resp.Body)
		fmt.Printf("Discord webhook returned non-2xx status: %d\n", resp.StatusCode) // body: %s\n", resp.StatusCode, string(bodyBytes))
	}
}

// Convenience function to send a simple audit log
func LogAuditEvent(title string, details []DiscordEmbedField, userID uint, userPrivilege Model.Privilege) {
	color := 0x778899 // LightSlateGray for general audit

	footerText := "Audit Log"
	footerText = fmt.Sprintf("Action by User ID: %d, Privilege: %s", userID, userPrivilege.String())

	embed := DiscordEmbed{
		Title:     title,
		Timestamp: time.Now().Format(time.RFC3339),
		Color:     color,
		Fields:    details,
		Footer: &DiscordEmbedFooter{
			Text: footerText,
		},
	}
	payload := DiscordWebhookPayload{
		Username: "Audit Bot",
		Embeds:   []DiscordEmbed{embed},
	}
	go func() {
		SendDiscordWebhook(Config.CurrentConfig.DiscordAuditWebhook, payload)
	}()
}

// Convenience function to send a moderator notification
func NotifyModerators(title string, description string, details []DiscordEmbedField, color int) {
	if color == 0 {
		color = 0xFFBF00 // Amber for general mod notifications
	}
	embed := DiscordEmbed{
		Title:       title,
		Description: description,
		Timestamp:   time.Now().Format(time.RFC3339),
		Color:       color, //
		Fields:      details,
		Footer: &DiscordEmbedFooter{
			Text: "Moderator Notification",
		},
	}
	payload := DiscordWebhookPayload{
		Username: "Mod Alert Bot",
		Embeds:   []DiscordEmbed{embed},
	}
	go func() {
		SendDiscordWebhook(Config.CurrentConfig.DiscordModWebhook, payload)
	}()
}
