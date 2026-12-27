<h1><img src="docs/favicon.svg" width="32" height="32" align="absmiddle" alt="Чертёж.онлайн">&nbsp;eskd</h1>

Открытый Go-пакет и CLI без внешних зависимостей для справочных расчётов ЕСКД и подготовки плоского ASCII DXF к лазерной, плазменной и гидроабразивной резке.

Интерактивный калькулятор форматов, масштабов и штампов работает на странице [cdwonline.github.io/eskd](https://cdwonline.github.io/eskd/).

## Что внутри

- **ГОСТ 2.301-68** (`formats.go`). Основные (A0–A5) и производные форматы листов, расчёт внутреннего поля рамки (20, 5, 5, 5 мм) и автоопределение формата по габаритам.
- **ГОСТ 2.302-68** (`scales.go`). Стандартный ряд масштабов уменьшения и увеличения (1:1000–100:1) и подбор наибольшего подходящего масштаба для рабочего поля над основной надписью Формы 1.
- **ГОСТ Р 2.104-2023** (`stamps.go`). Размеры и графы основных надписей Формы 1 (185×55 мм), Формы 2 (185×40 мм) и Формы 2а (185×15 мм).
- **Очистка ASCII DXF под резку** (`dxfcut.go`). Удаление текстов, размеров, выносок, штриховок, осевых и штриховых линий, нецелевых слоёв, внешней рамки листа и штампа в правом нижнем углу. На выходе чистый `AC1015` DXF в миллиметрах на слое `CUT` со сдвигом к `(0, 0)`, расчётом габаритов детали, длины реза и числа врезок.

## Установка

```bash
go get github.com/cdwonline/eskd
go install github.com/cdwonline/eskd/cmd/eskd@latest
```

## Примеры CLI

```bash
eskd formats
eskd detect 297 210
eskd scale 160 100 A4
eskd stamp 1
eskd dxf-clean testdata/flange_a4.dxf -o cut.dxf --json
```

Пример вывода на тестовом чертеже `testdata/flange_a4.dxf` (фланец 80×50 мм с тремя отверстиями внутри листа А4 с рамкой, штампом, осями и размерами).

```json
{
  "sheet_format": "A4",
  "width_mm": 80,
  "height_mm": 50,
  "cut_length_mm": 373.09733552923255,
  "entity_count": 4,
  "pierces": 4,
  "skipped_frame": 7,
  "skipped_by_layer": 1,
  "skipped_by_linetype": 1,
  "skipped_annotations": {
    "DIMENSION": 1,
    "TEXT": 1
  }
}
```

## Использование из Go

```go
package main

import (
	"fmt"
	"github.com/cdwonline/eskd"
)

func main() {
	f, landscape, _ := eskd.DetectSheet(420, 297, 2.0)
	s, _ := eskd.FitScale(260, 140, f.Name, landscape, 10)
	fmt.Println(f.Name, landscape, s.Label)
}
```

## Ограничения

Пакет читает только текстовый ASCII DXF (`LINE`, `CIRCLE`, `ARC`, `LWPOLYLINE`, `POLYLINE`/`VERTEX`). Бинарный DXF, DWG и проприетарные форматы `.cdw`, `.frw`, `.spw`, `.m3d` сюда не входят.

Если нужно открыть или перевести чертёж КОМПАС-3D или AutoCAD прямо в браузере, используйте онлайн-инструменты [Чертёж.онлайн](https://cdwonline.ru/).

- [Открыть CDW, FRW, SPW и M3D онлайн](https://cdwonline.ru/)
- [Перевести CDW в векторный PDF 1:1](https://cdwonline.ru/cdw-v-pdf)
- [Конвертировать CDW и FRW в DWG и DXF](https://cdwonline.ru/cdw-v-dwg)
- [Перевести DWG и DXF в CDW](https://cdwonline.ru/dwg-v-cdw)
- [Перевести векторный PDF в CDW](https://cdwonline.ru/pdf-v-cdw)
- [Пересохранить файл КОМПАС в старой версии v14–25](https://cdwonline.ru/smenit-versiyu-kompas)
- [Изменить основную надпись и текст в CDW онлайн](https://cdwonline.ru/pravka-cdw)

## Тесты

```bash
go test -v ./...
```

## Лицензия

MIT. Поддерживается командой [Чертёж.онлайн](https://cdwonline.ru/).
