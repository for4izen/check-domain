package discord

import (
	"fmt"
	"strings"
	"time"

	"domain-monitor/internal/domain"
)

// Discord colors
const (
	ColorGreen  = 0x2ECC71 // Available / Recovered / Renewed
	ColorYellow = 0xF1C40F // Expiring / Warning
	ColorOrange = 0xE67E22 // Redemption / Pending Delete
	ColorRed    = 0xE74C3C // Expired / Critical / Error
	ColorBlue   = 0x3498DB // Informational
)

type Field struct {
	Name   string `json:"name"`
	Value  string `json:"value"`
	Inline bool   `json:"inline,omitempty"`
}

type Footer struct {
	Text    string `json:"text"`
	IconURL string `json:"icon_url,omitempty"`
}

type Embed struct {
	Title       string    `json:"title"`
	Description string    `json:"description,omitempty"`
	Color       int       `json:"color"`
	Fields      []Field   `json:"fields,omitempty"`
	Footer      *Footer   `json:"footer,omitempty"`
	Timestamp   time.Time `json:"timestamp"`
}

type WebhookPayload struct {
	Username  string  `json:"username,omitempty"`
	AvatarURL string  `json:"avatar_url,omitempty"`
	Content   string  `json:"content,omitempty"`
	Embeds    []Embed `json:"embeds"`
}

// BuildAvailabilityEmbed creates a high priority alert for available domains
func BuildAvailabilityEmbed(d *domain.Domain, previousStatus domain.DomainStatus) Embed {
	return Embed{
		Title:       "🟢 DOMÍNIO DISPONÍVEL",
		Description: fmt.Sprintf("**%s** foi confirmado como disponível para registro!", d.Domain),
		Color:       ColorGreen,
		Fields: []Field{
			{Name: "Domínio", Value: fmt.Sprintf("`%s`", d.Domain), Inline: true},
			{Name: "TLD", Value: d.TLD, Inline: true},
			{Name: "Tipo", Value: string(d.MonitorType), Inline: true},
			{Name: "Status Anterior", Value: string(previousStatus), Inline: true},
			{Name: "Status Atual", Value: string(domain.StatusAvailable), Inline: true},
		},
		Footer: &Footer{
			Text: "Domain Monitor • Alta Prioridade",
		},
		Timestamp: time.Now().UTC(),
	}
}

// BuildExpiringEmbed creates an alert for domains nearing expiration
func BuildExpiringEmbed(d *domain.Domain, daysLeft int) Embed {
	title := "⚠️ DOMÍNIO VENCENDO"
	color := ColorYellow

	if daysLeft <= 7 {
		title = "🚨 DOMÍNIO CRÍTICO — VENCIMENTO IMINENTE"
		color = ColorRed
	}

	expStr := "Desconhecida"
	if d.ExpiresAt != nil {
		expStr = d.ExpiresAt.Format("02/01/2006")
	}

	return Embed{
		Title:       title,
		Description: fmt.Sprintf("O domínio **%s** está próximo da data de expiração.", d.Domain),
		Color:       color,
		Fields: []Field{
			{Name: "Domínio", Value: fmt.Sprintf("`%s`", d.Domain), Inline: true},
			{Name: "Dias Restantes", Value: fmt.Sprintf("**%d dias**", daysLeft), Inline: true},
			{Name: "Data de Expiração", Value: expStr, Inline: true},
			{Name: "Registrador", Value: safeString(d.Registrar, "N/A"), Inline: true},
			{Name: "Tipo de Monitor", Value: string(d.MonitorType), Inline: true},
		},
		Footer: &Footer{
			Text: "Domain Monitor • Alerta de Vencimento",
		},
		Timestamp: time.Now().UTC(),
	}
}

// BuildRenewedEmbed creates an alert for detected domain renewals
func BuildRenewedEmbed(d *domain.Domain, oldExp, newExp time.Time) Embed {
	return Embed{
		Title:       "✅ DOMÍNIO RENOVADO",
		Description: fmt.Sprintf("O domínio **%s** foi renovado com sucesso!", d.Domain),
		Color:       ColorGreen,
		Fields: []Field{
			{Name: "Domínio", Value: fmt.Sprintf("`%s`", d.Domain), Inline: true},
			{Name: "Expiração Anterior", Value: oldExp.Format("02/01/2006"), Inline: true},
			{Name: "Nova Expiração", Value: newExp.Format("02/01/2006"), Inline: true},
			{Name: "Registrador", Value: safeString(d.Registrar, "N/A"), Inline: true},
		},
		Footer: &Footer{
			Text: "Domain Monitor • Renovação Confirmada",
		},
		Timestamp: time.Now().UTC(),
	}
}

// BuildPendingDeleteEmbed creates an alert when domain enters redemption or pending delete
func BuildPendingDeleteEmbed(d *domain.Domain, status domain.DomainStatus) Embed {
	title := "⚠️ PENDING DELETE"
	desc := "O domínio entrou em processo de Pending Delete. O monitoramento de disponibilidade foi intensificado."
	color := ColorOrange

	if status == domain.StatusRedemption {
		title = "⚠️ REDEMPTION PERIOD"
		desc = "O domínio entrou em período de Redemption."
	} else if status == domain.StatusExpired {
		title = "🚨 DOMÍNIO EXPIRADO"
		desc = "O domínio expirou e não foi renovado pelo proprietário."
		color = ColorRed
	}

	return Embed{
		Title:       title,
		Description: desc,
		Color:       color,
		Fields: []Field{
			{Name: "Domínio", Value: fmt.Sprintf("`%s`", d.Domain), Inline: true},
			{Name: "Status", Value: string(status), Inline: true},
			{Name: "Tipo de Monitor", Value: string(d.MonitorType), Inline: true},
		},
		Footer: &Footer{
			Text: "Domain Monitor • Ciclo de Vida",
		},
		Timestamp: time.Now().UTC(),
	}
}

// BuildGenericEventEmbed creates an embed for general state changes (nameserver, registrar, status)
func BuildGenericEventEmbed(d *domain.Domain, event domain.DomainEvent) Embed {
	var fields []Field
	fields = append(fields, Field{Name: "Domínio", Value: fmt.Sprintf("`%s`", d.Domain), Inline: true})
	fields = append(fields, Field{Name: "Evento", Value: string(event.EventType), Inline: true})

	switch event.EventType {
	case domain.EventNameserversChanged:
		if oldNS, ok := event.OldValue["nameservers"].([]interface{}); ok {
			fields = append(fields, Field{Name: "Nameservers Anteriores", Value: strings.Join(interfaceSliceToStrings(oldNS), ", "), Inline: false})
		}
		if newNS, ok := event.NewValue["nameservers"].([]interface{}); ok {
			fields = append(fields, Field{Name: "Novos Nameservers", Value: strings.Join(interfaceSliceToStrings(newNS), ", "), Inline: false})
		}
	case domain.EventRegistrarChanged:
		fields = append(fields, Field{Name: "Registrador Anterior", Value: fmt.Sprintf("%v", event.OldValue["registrar"]), Inline: true})
		fields = append(fields, Field{Name: "Novo Registrador", Value: fmt.Sprintf("%v", event.NewValue["registrar"]), Inline: true})
	}

	return Embed{
		Title:       fmt.Sprintf("ℹ️ Alteração Detectada: %s", event.EventType),
		Description: fmt.Sprintf("Houve uma alteração no registro do domínio **%s**.", d.Domain),
		Color:       ColorBlue,
		Fields:      fields,
		Footer: &Footer{
			Text: "Domain Monitor • Detecção de Mudanças",
		},
		Timestamp: time.Now().UTC(),
	}
}

func safeString(ptr *string, fallback string) string {
	if ptr != nil && *ptr != "" {
		return *ptr
	}
	return fallback
}

func interfaceSliceToStrings(arr []interface{}) []string {
	var res []string
	for _, v := range arr {
		res = append(res, fmt.Sprintf("%v", v))
	}
	return res
}
