import { Button } from '../shared/ui/Button'
import { Dialog } from '../shared/ui/Dialog'
import { DropdownMenu } from '../shared/ui/DropdownMenu'
import { Input } from '../shared/ui/Input'
import { Tabs } from '../shared/ui/Tabs'

export function ComponentPreview() {
  return <section className="component-preview" aria-labelledby="page-title">
    <h1 id="page-title">Проверка компонентов</h1>
    <div className="preview-row">
      <Button variant="primary">Основное действие</Button>
      <Button variant="danger">Удалить</Button>
      <Button disabled>Недоступно</Button>
      <Button loading>Загрузка</Button>
    </div>
    <Input id="preview-input" label="Название" placeholder="Введите название" />
    <Dialog trigger={<Button>Открыть диалог</Button>} title="Пример диалога" description="Проверка доступности диалога"><p>Содержимое диалога</p></Dialog>
    <DropdownMenu trigger={<Button>Открыть меню</Button>} label="Действия" items={[{ label: 'Первое действие', onSelect: () => undefined }, { label: 'Второе действие', onSelect: () => undefined }]} />
    <Tabs label="Пример вкладок" defaultValue="one" tabs={[{ value: 'one', label: 'Первая', content: <p>Первая вкладка</p> }, { value: 'two', label: 'Вторая', content: <p>Вторая вкладка</p> }]} />
  </section>
}
