import { Activity, Download, Disc3, FolderOpen, Radio } from 'lucide-react'

export const sections = [
  { path: '/downloads', label: 'Загрузки', description: 'Здесь появятся загрузки и очередь.', icon: Download },
  { path: '/soundcloud', label: 'SoundCloud', description: 'Здесь появится поиск музыки в SoundCloud.', icon: Disc3 },
  { path: '/library', label: 'Медиатека', description: 'Здесь появятся папки и треки медиатеки.', icon: FolderOpen },
  { path: '/radar', label: 'Радар', description: 'Здесь появятся новые релизы ваших артистов.', icon: Radio },
  { path: '/audit', label: 'Аудит', description: 'Здесь появится проверка медиатеки.', icon: Activity },
] as const

export type Section = (typeof sections)[number]
