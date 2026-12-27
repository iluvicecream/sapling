job "milo" {
  datacenters = ["dc1"]
  type        = "service"

  group "milo" {
    count = 1

    volume "mononoke_data" {
      type      = "host"
      source    = "mononoke_data"
      read_only = false
    }

    restart {
      attempts = 5
      interval = "5m"
      delay    = "5s"
      mode     = "delay"
    }

    task "milo-server" {
      driver = "exec"

      volume_mount {
        volume      = "mononoke_data"
        destination = "/srv/mononoke"
        read_only   = false
      }

      config {
        command = "/srv/mononoke/milo/bin/milo-server"
        args = [
          "--listen", "127.0.0.1:8090",
          "--root-dir", "/srv/mononoke/milo",
          "--data-dir", "/srv/mononoke/milo/data",
          "--auto-start",
        ]
      }

      env {
        PATH = "/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin"
      }

      resources {
        cpu        = 1000
        memory     = 512
        memory_max = 1536
      }

      kill_timeout = "15s"
    }
  }
}
