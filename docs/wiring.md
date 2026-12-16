# Wiring dan Pin Map (ESP32-S3 / Wokwi)

Dokumen ini merinci koneksi hardware simulasi pada `firmware/diagram.json` dan konstanta pin di `firmware/include/app_config.h`. Board yang dipakai: **ESP32-S3 DevKitC-1**.

## Screenshot Rangkaian Wokwi

![Rangkaian Wokwi](../screenshots/wokwi.png)

Screenshot simulator Wokwi: ESP32-S3 dengan dua potensiometer ADC (getaran/arus), tombol START/STOP/RESET, saklar E-stop dan SIM UPLINK LOSS, relay motor, servo valve pendingin, buzzer, LED state, serta OLED I2C. Tidak ada DHT22/MPU6050 pada wiring saat ini.

## Ringkasan Pin

| Fungsi | GPIO | Mode / Konfigurasi | Catatan |
|---|---|---|---|
| Potensiometer getaran `SIG` | 1 | ADC1 12-bit | Skala 0..1 g (raw 0..4095) |
| Potensiometer arus `SIG` | 2 | ADC1 12-bit | Skala 0..5 A (raw 0..4095) |
| Tombol START | 10 | `INPUT_PULLUP`, active-low | Debounce 35 ms, hotkey Wokwi `s` |
| Tombol STOP | 11 | `INPUT_PULLUP`, active-low | Debounce 35 ms, hotkey Wokwi `t` |
| Tombol RESET | 12 | `INPUT_PULLUP`, active-low | Debounce 35 ms, hotkey Wokwi `r` |
| Saklar E-STOP | 13 | `INPUT_PULLUP`, active-low | Kiri = terhubung GND = e-stop aktif; kanan = aman |
| Saklar SIM UPLINK LOSS | 14 | `INPUT_PULLUP`, active-low | Kiri = simulasi uplink putus; kanan = normal |
| Relay motor `IN` | 15 | Digital output | Modul relay `pnp`: HIGH = COM–NO = motor ON |
| Buzzer | 16 | Digital output / `tone()` | Piezo, alarm saat `FAULT` |
| LED IDLE (hijau) | 17 | Digital output | HIGH saat state `IDLE` |
| LED RUNNING (kuning) | 18 | Digital output | HIGH saat state `RUNNING` |
| LED FAULT (merah) | 21 | Digital output | HIGH saat state `FAULT` |
| Servo valve pendingin | 7 | PWM (50 Hz, 500–2400 µs) | 0° tertutup, 90° terbuka |
| OLED SSD1306 `SDA` | 8 | I2C | Alamat `0x3C` |
| OLED SSD1306 `SCL` | 9 | I2C | — |

## Koneksi Detail per Komponen

### OLED SSD1306 (I2C)

| Pin OLED | Ke ESP32 |
|---|---|
| VCC | `3V3.1` |
| GND | `GND.1` |
| SDA | GPIO 8 |
| SCL | GPIO 9 |

OLED diinisialisasi di `setup()` dengan `Wire.begin(Pins::OledSda, Pins::OledScl)` dan alamat `0x3C`.

### Potensiometer getaran dan arus

| Komponen | Pin | Ke ESP32 |
|---|---|---|
| Potensiometer getaran | VCC / GND / SIG | `3V3.1` / `GND.1` / GPIO 1 |
| Potensiometer arus | VCC / GND / SIG | `3V3.1` / `GND.1` / GPIO 2 |

Keduanya dibaca ADC 12-bit (0..4095) dengan filter EMA 0,5 setiap 500 ms: getaran 0..1 g, arus 0..5 A.

### Tombol lokal dan saklar

| Komponen | Terminal 1 | Terminal 2 | Perilaku |
|---|---|---|---|
| Pushbutton START | GPIO 10 | GND | Tekan = LOW, rising edge setelah debounce |
| Pushbutton STOP | GPIO 11 | GND | Tekan = LOW |
| Pushbutton RESET | GPIO 12 | GND | Tekan = LOW |
| Slide switch E-STOP | GND (`GND.2`) | GPIO 13 | Posisi kiri menutup ke GND → e-stop aktif |
| Slide switch SIM UPLINK LOSS | GND (`GND.2`) | GPIO 14 | Posisi kiri menutup ke GND → uplink dipaksa putus |

Semua pin tombol/saklar memakai `INPUT_PULLUP`, sehingga kondisi idle = HIGH. Di Wokwi, tombol START/STOP/RESET juga dapat dipicu lewat keyboard (`s`, `t`, `r`).

### Relay motor dan indikator motor

| Pin | Koneksi |
|---|---|
| Relay `VCC` | ESP32 `3V3.2` |
| Relay `GND` | ESP32 `GND.3` |
| Relay `IN` | ESP32 GPIO 15 |
| Relay `COM` | ESP32 `3V3.2` |
| Relay `NO` | Resistor 220 Ω (`rMotor`) → LED MOTOR anode (`A`) |
| LED MOTOR cathode (`C`) | ESP32 `GND.4` |

Modul relay diset `transistor: "pnp"` di Wokwi; firmware menulis HIGH saat motor ON dan LOW saat OFF. Aktuator hanya ON ketika state `RUNNING`.

### Servo valve pendingin

| Pin Servo | Ke |
|---|---|
| `V+` | ESP32 `5V` |
| `GND` | ESP32 `GND.3` |
| `PWM` | ESP32 GPIO 7 |

- Posisi 0° = valve tertutup, 90° = terbuka.
- Terbuka saat `RUNNING`, atau saat `IDLE` dengan getaran ≥ 0.40 g / arus ≥ 3.2 A (auto-cooling); tertutup saat keduanya ≤ 90% ambang warning atau state `FAULT`/`BOOT`.

### Buzzer dan LED state

| Komponen | Anode / Terminal positif | Katode / Terminal negatif | Catatan |
|---|---|---|---|
| Buzzer | Pin 2 → GPIO 16 | Pin 1 → `GND.2` | Beep 2000 Hz 150 ms tiap 700 ms saat `FAULT` |
| LED IDLE (hijau) | Anode → GPIO 17 | Katode → 220 Ω → `GND.3` | HIGH = IDLE |
| LED RUNNING (kuning) | Anode → GPIO 18 | Katode → 220 Ω → `GND.3` | HIGH = RUNNING |
| LED FAULT (merah) | Anode → GPIO 21 | Katode → 220 Ω → `GND.4` | HIGH = FAULT |

## Catatan Simulasi Wokwi

- `firmware/wokwi.toml` menunjuk ke `.pio/build/esp32-s3-devkitm-1/firmware.bin` dan `.elf`; build dulu dengan `pio run -e esp32-s3-devkitm-1` sebelum menjalankan simulator.
- Semua tegangan logika memakai 3V3 kecuali servo `V+` yang memakai 5V.
- Pastikan pin GND yang berbeda (`GND.1`..`GND.4`) tetap satu net melalui board; pada diagram Wokwi semuanya terhubung ke ground board.
- Konstanta pin didefinisikan di namespace `Pins` pada `firmware/include/app_config.h`; mengubah wiring fisik/simulasi berarti mengubah konstanta tersebut.
