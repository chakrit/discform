terraform {
  required_version = ">= 1.6.0"

  required_providers {
    discform = {
      # The address only matters as a key for dev_overrides in ~/.tofurc.
      # Never published to a registry.
      source  = "registry.opentofu.org/chakrit/discform"
      version = "0.0.1"
    }
  }
}

provider "discform" {
  # token = "..."   # or set DISCORD_TOKEN in env
}
