variable "connect_instance_id" {
  type = string
}

data "awscontrib_connect_queues" "support" {
  instance_id   = var.connect_instance_id
  name_contains = "Support"
  tags = {
    environment = "production"
  }
}

output "support_queue_ids" {
  value = [for queue in data.awscontrib_connect_queues.support.queues : queue.id]
}
