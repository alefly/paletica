# Источники

- Исходный контракт владельца проекта: api_levels.md.
- CIEDE2000: Sharma, Wu, Dalal, 2005, Implementation Notes, Supplementary Test Data, and Mathematical Observations: https://www.hajim.rochester.edu/ece/sites/gsharma/ciede2000/
- Числовые эталоны для тестов: https://www.hajim.rochester.edu/ece/sites/gsharma/ciede2000/dataNprograms/ciede2000testdata.txt . Реализация Go написана в этом проекте; MATLAB/Excel-код источника не включён.
- Ubuntu nginx: https://ubuntu.com/server/docs/how-to/web-services/configure-nginx/
- systemd.service: https://www.freedesktop.org/software/systemd/man/latest/systemd.service.html

ΔE00 проверяется между target-цветами из JSON, после преобразования sRGB в CIELAB с белой точкой D65. Формула не описывает смешивание пигментов в игре.
