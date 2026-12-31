# Home Assistant Setecna add-on

This repository contains the Home Assistant add-on for importing data from a Setecna REG system through MQTT.

The project is an independent integration developed by reverse engineering the Setecna web interface. It is not officially supported by Setecna.

[![Add this repository to Home Assistant](https://my.home-assistant.io/badges/supervisor_add_addon_repository.svg)](https://my.home-assistant.io/redirect/supervisor_add_addon_repository/?repository_url=https%3A%2F%2Fgithub.com%2Fdjalvin79%2Fhomeassistant-addon-setecna)

![Supports aarch64](https://img.shields.io/badge/aarch64-supported-green.svg)
![Supports amd64](https://img.shields.io/badge/amd64-supported-green.svg)

## Features

The add-on creates an MQTT device with measurement, diagnostic and configuration entities from the Setecna REG system.

It also provides an optional advanced integration mode that exposes native Home Assistant entities where supported, including climate entities.

![MQTT device page](docs/mqtt_device_page.PNG)

![Climate entity](docs/climate_entity.PNG)

## Supported architectures

- aarch64
- amd64

32-bit architectures (armhf, armv7 and i386) are not supported by current Home Assistant releases.
