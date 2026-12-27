resource "hiok_ai_suite" "main" {
  name            = "main"
  subscription_id = var.subscription_id
}

resource "hiok_ai_guardrail" "private" {
  suite_id = hiok_ai_suite.main.id
  name     = "private"
  config   = jsonencode({ pii = { mode = "redact" }, secrets = { mode = "block" } })
}

resource "hiok_ai_key" "website" {
  suite_id            = hiok_ai_suite.main.id
  name                = "website"
  monthly_token_limit = 1000000
  guardrail_id        = hiok_ai_guardrail.private.id
}

output "ai_key" {
  value     = hiok_ai_key.website.secret
  sensitive = true
}
