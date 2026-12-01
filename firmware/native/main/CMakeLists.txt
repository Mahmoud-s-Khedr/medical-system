idf_component_register(
    SRCS "main.cpp" "acquisition.cpp" "batching.cpp" "serial.cpp" "raw.cpp"
         "i2c_bus.cpp" "ad8232.cpp" "max30101.cpp" "max30205.cpp" "wifi.cpp"
    INCLUDE_DIRS "."
    REQUIRES esp_psram esp_adc esp_driver_gpio esp_driver_i2c esp_driver_uart esp_timer esp_hw_support
             esp_wifi esp_event esp_netif nvs_flash)
