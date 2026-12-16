-- name: WebhooksServiceGetAllWebhooks :many
SELECT * FROM webhooks
ORDER BY created_at DESC;
