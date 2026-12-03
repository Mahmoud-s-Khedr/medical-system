idf_component_register(
    SRCS "main.cpp" "acquisition.cpp" "batching.cpp" "mqtt.cpp" "raw.cpp"
         "i2c_bus.cpp" "ad8232.cpp" "max30102.cpp" "max30205.cpp" "wifi.cpp" "sensor_debug.cpp"
    INCLUDE_DIRS "."
    REQUIRES esp_psram esp_adc esp_driver_gpio esp_driver_i2c esp_timer esp_hw_support
             mqtt esp_wifi esp_event esp_netif nvs_flash)
