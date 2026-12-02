variable "private_key_pem" {
  type      = string
  sensitive = true
  ephemeral = true
}

resource "nd_web_server_certificate" "dashboard" {
  certificate_pem    = file("${path.module}/dashboard.pem")
  private_key_pem_wo = var.private_key_pem
}
