package discord

import (
	"context"
	"fmt"
	"time"

	"domain-monitor/internal/domain"
	"domain-monitor/internal/logging"
)

type Notifier struct {
	client           *Client
	globalWebhookURL string
	notifRepo        domain.NotificationRepository
}

func NewNotifier(client *Client, globalWebhookURL string, notifRepo domain.NotificationRepository) *Notifier {
	return &Notifier{
		client:           client,
		globalWebhookURL: globalWebhookURL,
		notifRepo:        notifRepo,
	}
}

// ResolveWebhook selects domain webhook URL or falls back to global webhook URL
func (n *Notifier) ResolveWebhook(d *domain.Domain) string {
	if d != nil && d.DiscordWebhookURL != nil && *d.DiscordWebhookURL != "" {
		return *d.DiscordWebhookURL
	}
	return n.globalWebhookURL
}

// NotifyAvailability delivers high priority alert when a domain is confirmed available
func (n *Notifier) NotifyAvailability(ctx context.Context, d *domain.Domain, previousStatus domain.DomainStatus) error {
	webhookURL := n.ResolveWebhook(d)
	if webhookURL == "" || !d.DiscordNotificationsEnabled {
		return nil
	}

	identifier := fmt.Sprintf("available_%d", time.Now().Unix()/3600) // Deduplicate within 1h
	shouldSend, err := n.notifRepo.ShouldSend(ctx, d.ID, "DISCORD", "AVAILABILITY", identifier)
	if err != nil || !shouldSend {
		return nil
	}

	embed := BuildAvailabilityEmbed(d, previousStatus)
	payload := WebhookPayload{
		Content: "@everyone 🚨 **ALERTA DE ALTA PRIORIDADE:** Domínio disponível!",
		Embeds:  []Embed{embed},
	}

	notifRecord := &domain.DomainNotification{
		DomainID:   d.ID,
		Channel:    "DISCORD",
		Type:       "AVAILABILITY",
		Identifier: identifier,
		Payload:    map[string]interface{}{"status": "AVAILABLE"},
	}
	_ = n.notifRepo.RecordNotification(ctx, notifRecord)

	if err := n.client.SendWebhook(ctx, webhookURL, payload); err != nil {
		_ = n.notifRepo.MarkFailed(ctx, notifRecord.ID, err.Error())
		return err
	}

	_ = n.notifRepo.MarkSent(ctx, notifRecord.ID)
	logging.Info("discord availability alert sent", logging.Fields{"domain": d.Domain})
	return nil
}

// NotifyExpiringMilestone delivers expiration warning at specific milestone (90, 60, 30, 15, 7, 3, 1, 0 days)
func (n *Notifier) NotifyExpiringMilestone(ctx context.Context, d *domain.Domain, milestone int) error {
	webhookURL := n.ResolveWebhook(d)
	if webhookURL == "" || !d.DiscordNotificationsEnabled {
		return nil
	}

	identifier := fmt.Sprintf("%d_DAYS", milestone)
	shouldSend, err := n.notifRepo.ShouldSend(ctx, d.ID, "DISCORD", "EXPIRATION", identifier)
	if err != nil || !shouldSend {
		return nil
	}

	daysLeft := milestone
	if d.DaysUntilExpiration != nil {
		daysLeft = *d.DaysUntilExpiration
	}

	embed := BuildExpiringEmbed(d, daysLeft)
	var content string
	if milestone <= 3 {
		content = "🚨 **Atenção:** Domínio em estado crítico de expiração!"
	}

	payload := WebhookPayload{
		Content: content,
		Embeds:  []Embed{embed},
	}

	notifRecord := &domain.DomainNotification{
		DomainID:   d.ID,
		Channel:    "DISCORD",
		Type:       "EXPIRATION",
		Identifier: identifier,
		Payload:    map[string]interface{}{"milestone": milestone, "days_left": daysLeft},
	}
	_ = n.notifRepo.RecordNotification(ctx, notifRecord)

	if err := n.client.SendWebhook(ctx, webhookURL, payload); err != nil {
		_ = n.notifRepo.MarkFailed(ctx, notifRecord.ID, err.Error())
		return err
	}

	_ = n.notifRepo.MarkSent(ctx, notifRecord.ID)
	logging.Info("discord expiration alert sent", logging.Fields{"domain": d.Domain, "milestone": milestone})
	return nil
}

// NotifyRenewed delivers renewal notification
func (n *Notifier) NotifyRenewed(ctx context.Context, d *domain.Domain, oldExp, newExp time.Time) error {
	webhookURL := n.ResolveWebhook(d)
	if webhookURL == "" || !d.DiscordNotificationsEnabled {
		return nil
	}

	identifier := fmt.Sprintf("renewed_%s", newExp.Format("2006-01-02"))
	shouldSend, err := n.notifRepo.ShouldSend(ctx, d.ID, "DISCORD", "RENEWAL", identifier)
	if err != nil || !shouldSend {
		return nil
	}

	embed := BuildRenewedEmbed(d, oldExp, newExp)
	payload := WebhookPayload{
		Embeds: []Embed{embed},
	}

	notifRecord := &domain.DomainNotification{
		DomainID:   d.ID,
		Channel:    "DISCORD",
		Type:       "RENEWAL",
		Identifier: identifier,
		Payload:    map[string]interface{}{"new_expires_at": newExp.Format(time.RFC3339)},
	}
	_ = n.notifRepo.RecordNotification(ctx, notifRecord)

	if err := n.client.SendWebhook(ctx, webhookURL, payload); err != nil {
		_ = n.notifRepo.MarkFailed(ctx, notifRecord.ID, err.Error())
		return err
	}

	_ = n.notifRepo.MarkSent(ctx, notifRecord.ID)
	logging.Info("discord renewal alert sent", logging.Fields{"domain": d.Domain})
	return nil
}

// NotifyStatusChange delivers notification for life cycle status changes
func (n *Notifier) NotifyStatusChange(ctx context.Context, d *domain.Domain, ev domain.DomainEvent) error {
	webhookURL := n.ResolveWebhook(d)
	if webhookURL == "" || !d.DiscordNotificationsEnabled {
		return nil
	}

	identifier := fmt.Sprintf("%s_%s_%d", ev.EventType, d.Status, time.Now().Unix()/1800)
	shouldSend, err := n.notifRepo.ShouldSend(ctx, d.ID, "DISCORD", "STATUS_CHANGE", identifier)
	if err != nil || !shouldSend {
		return nil
	}

	var embed Embed
	if d.Status == domain.StatusPendingDelete || d.Status == domain.StatusRedemption || d.Status == domain.StatusExpired {
		embed = BuildPendingDeleteEmbed(d, d.Status)
	} else {
		embed = BuildGenericEventEmbed(d, ev)
	}

	payload := WebhookPayload{
		Embeds: []Embed{embed},
	}

	notifRecord := &domain.DomainNotification{
		DomainID:   d.ID,
		Channel:    "DISCORD",
		Type:       "STATUS_CHANGE",
		Identifier: identifier,
		EventID:    &ev.ID,
		Payload:    map[string]interface{}{"event": ev.EventType, "status": d.Status},
	}
	_ = n.notifRepo.RecordNotification(ctx, notifRecord)

	if err := n.client.SendWebhook(ctx, webhookURL, payload); err != nil {
		_ = n.notifRepo.MarkFailed(ctx, notifRecord.ID, err.Error())
		return err
	}

	_ = n.notifRepo.MarkSent(ctx, notifRecord.ID)
	return nil
}
