# Дизайн-система Soft Black — Task #3

Статус: проект. Визуальный эталон: `docs/design/prototype.html` (v0.19). Прототип определяет визуальный результат, а не архитектуру CSS/JS.

## 1. Цветовые токены

| Токен | Значение | Назначение |
|---|---|---|
| `--bg` | `#080808` | Фон приложения (глубокий нейтральный чёрный) |
| `--panel` | `#111111` | Основная поверхность |
| `--surface-2` | `#181818` | Вторичная поверхность |
| `--border` | `#292929` | Границы |
| `--fg` | `#E8E8E8` | Основной текст |
| `--muted` | `#969696` | Вторичный текст, подсказки |
| `--primary` | `#E0E0E0` | Основное действие (кнопка primary) |
| `--primary-hover` | `#F2F2F2` | Наведение на primary |
| `--success` | `#63C29A` | Успех |
| `--warning` | `#E6B35A` | Предупреждение |
| `--error` | `#E06C75` | Ошибка |
| `--progress` | `#8293AB` | Индикатор прогресса, акцент |

Цвет преимущественно для статусов. Без градиентов, без blur, без backdrop-filter, без glassmorphism, без декоративного свечения.

## 2. Типографика

- Семейство: `Inter, system-ui, sans-serif`
- Базовый размер: `14px`, высота строки `1.45`
- h1: `27px`, `font-weight: 650`, `letter-spacing: -0.8px`
- h2: `17px`
- h3: `14px`
- small: `12px`
- `.muted`: цвет `#969696`

## 3. Отступы и размеры

- Кнопка: `padding: 8px 12px` (desktop), `min-height: 44px` (mobile)
- Input: `padding: 9px 11px`, `border-radius: 6px`
- Scratch border-radius: кнопка `7px`, input `6px`, логотип `9px`, панель `18px`, обложка `11px`, прогресс `999px`, модал `22px`, toast `16px`, навигация `14px`
- На мобильных: модалки и инспекторы без скругления (`border-radius: 0`), панели `16px`

## 4. Визуальные состояния

- Кнопка по умолчанию: фон `#181818`, граница `1px solid #292929`, текст `#E8E8E8`
- Кнопка hover: фон `#222222`
- Кнопка primary: фон `#E0E0E0`, текст `#101010`, граница `#E0E0E0`
- Кнопка primary hover: фон `#F2F2F2` (только для доступной кнопки)
- Для primary фон и текст переключаются одновременно без перехода `background-color`: при смене disabled/enabled контраст не должен временно падать ниже WCAG AA. Анимация нажатия и границы сохраняется.
- Кнопка disabled: фон `#242424`, текст `#858585`, граница `#303030`
- Кнопка ghost: прозрачный фон, без границы
- Focus-visible: `outline: 2px solid #8293AB`, `outline-offset: 2px`
- Выделение строки/элемента: фон `#222222`

## 5. Motion-токены

| Токен | Значение | Назначение |
|---|---|---|
| `--motion-fast` | `140ms` | Быстрые переходы цвета/границы |
| `--motion-panel` | `260ms` | Раскрытие панелей |
| `--motion-ease` | `cubic-bezier(.22,.75,.25,1)` | Основное easing |
| `--button-time` | `280ms` | Анимация нажатия кнопки |
| `--button-ease` | `cubic-bezier(.16,1,.3,1)` | Easing кнопки |

Анимации:
- Мягкое сжатие кнопки при нажатии: `transform: scale(0.97)`
- Плавное возвращение: transition на `transform`, `background-color`, `border-color`
- Плавное изменение цвета: `transition: background-color 220ms ease`
- Мягкое движение иконок: `transform` на иконках
- Плавное раскрытие меню: анимация `menu-enter` (170ms)
- Поворот стрелок: `transform: rotate(180deg)` для выпадающих списков
- Переходы между страницами: плавные, без скачков компоновки
- Плавное открытие/закрытие панелей: `transform` + `opacity`
- Выезд полноэкранных мобильных редакторов: снизу вверх
- Изменение ширины прогресс-индикаторов: `transition: width 450ms`
- Плавное изменение выделения элементов: `background-color` transition

Запрещено: скачки компоновки, декоративные бесконечные анимации, анимации блокирующие действие, градиентные shimmer-эффекты, полупрозрачные и размытые поверхности.

Обязательная поддержка `prefers-reduced-motion`: все анимации отключаются.

Разделение: простые переходы — CSS transitions; сложные (раскрытие меню, переходы между страницами, мобильные редакторы) — Motion.

## 6. Breakpoints и адаптивность

| Breakpoint | Значение | Назначение |
|---|---|---|
| Mobile | `< 768px` | Нижняя навигация, полноэкранные редакторы |
| Tablet | `768–1024px` | Компактные таблицы, контекстные инспекторы |
| Desktop | `> 1024px` | Сворачиваемая боковая навигация, полные таблицы |

Проверяемые ширины: 320, 360, 390, 412, 430, 480, 630, 768, 1024, 1440, 1920 px.

Адаптивность определяется доступной шириной контейнера, не User-Agent.

Обязательные требования:
- Никакой горизонтальной прокрутки во всех разделах, формах, таблицах, фильтрах, меню, панелях, модальных окнах.
- `overflow-x: hidden` не является достаточным исправлением; содержимое не обрезается.
- Учёт safe-area (env(safe-area-inset-*)).
- Корректная работа экранной клавиатуры.
- Сохранение состояния и позиции прокрутки.
- Мобильный landscape, длинные названия, увеличение масштаба, крупный системный шрифт.
- Playwright проверяет `scrollWidth <= clientWidth` документа и ключевых контейнеров, отсутствие скрытых действий и достижимость содержимого при меню, диалогах, вложенных редакторах, клавиатуре и safe-area; скриншот сам по себе не подтверждает доступность.

## 7. Общие компоненты (спецификация)

| Компонент | Назначение | Варианты | Размеры | Состояния | Адаптация mobile | Анимация |
|---|---|---|---|---|---|---|
| Button | Основное действие | primary, ghost, danger | default, compact | default, hover, active, disabled, loading | Полная ширина, min-height 44px | scale(0.97) на active |
| IconButton | Действие только иконка | default, compact | small, medium | default, active, disabled | Подсказка (tooltip) | scale |
| Input | Текстовый ввод | text, number, password, search | default, compact | default, focus, error, disabled | min-height 44px, font-size 16px | focus outline |
| SearchInput | Поиск | default | default | default, focus, empty | Полная ширина, кнопка очистки | focus |
| Select | Выбор из списка | default, searchable | default, compact | default, open, selected, disabled | Выпадающий список, min-height 44px | rotate стрелка |
| DropdownMenu | Контекстные действия | default, compact | default | default, open | Выезжающий месяц | menu-enter |
| Dialog | Модальное окно | default, fullscreen | default, small, large | default, open, closing | Полноэкранный на mobile | slide-up |
| ResponsivePanel | Боковая панель | collapsed, expanded | default | default, collapsed | Bottom nav на mobile | slide |
| Checkbox | Флажок | default | default | default, checked, indeterminate, disabled | min-height 44px | scale |
| Status | Статусная метка | success, warning, error, info | small, default | default | Текст + цвет | fade |
| Progress | Индикатор прогресса | determinate, indeterminate | default | default, complete | Полная ширина | width transition |
| Tabs | Вкладки | default, underline | default | default, active | Горизонтальный скролл | border-bottom |
| AdaptiveTable | Таблица с сортировкой | default, compact | default | default, loading, empty | Вертикальный скролл, скрытые колонки | row hover |
| ResponsiveList | Список элементов | default, compact | default | default, loading, empty | Одна колонка на mobile | item appear |
| ContextualActions | Контекстные действия | default, icon | default | default, open | Контекстное меню | slide-up |
| Breadcrumbs | Навигационная цепочка | default | default | default | Скрытие промежуточных | fade |
| Toast | Уведомление | info, success, warning, error | default | default, auto-dismiss | Нижний край, safe-area | toast-enter |
| Skeleton | Заглушка загрузки | text, image, table | default | default | Адаптивная ширина | pulse |
| EmptyState | Пустое состояние | default, with-action | default | default | Центрирование | fade |
| ErrorState | Состояние ошибки | default, with-retry | default | default | Центрирование | fade |
| Navigation | Навигация | sidebar, bottom | default | default, active | Bottom на mobile | slide |

Принцип композиции: Radix UI primitives + собственные стили Tailwind. Не универсальные компоненты без реального сценария.
