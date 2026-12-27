resource "hiok_cost_alert" "monthly" {
  scope_type            = "subscription"
  scope_id              = var.subscription_id
  threshold_amount_usd  = 100
  notify_at_percentages = [50, 80, 100]
}
