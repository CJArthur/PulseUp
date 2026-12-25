import { ref } from 'vue'

// Состояние кабинета приходит с сервера. Выбранная вкладка хранится в браузере.
export const page = ref(null)
export const tab = ref('')
export const busy = ref(false)
export const notice = ref('')
export const credentials = ref('')
let timer

export function notify(text) {
  clearTimeout(timer)
  notice.value = text
  timer = setTimeout(() => { notice.value = '' }, 4500)
}

async function loadPage(next, selected = '') {
  const params = new URLSearchParams({ tab: next, class: selected })
  const response = await fetch('/api/state?' + params, { cache: 'no-store' })
  if (!response.ok) throw new Error('Не удалось загрузить кабинет')
  const data = await response.json()
  tab.value = data.Me.ID ? next : ''
  page.value = data
}

export async function navigate(next, selected = '') {
  if (busy.value) return
  busy.value = true
  try {
    await loadPage(next, selected)
    window.scrollTo(0, 0)
  } catch (error) {
    notify(error.message)
  } finally {
    busy.value = false
  }
}

// URLSearchParams сохраняет все отметки из списка участников.
export async function send(path, fields = {}) {
  if (busy.value) return false
  busy.value = true
  notice.value = ''
  try {
    const response = await fetch('/api/' + path, {
      method: 'POST', body: new URLSearchParams(fields)
    })
    if (!response.ok) {
      if ([401,403].includes(response.status) && page.value?.Me.ID) await loadPage('')
      throw new Error((await response.text()).trim())
    }
    const result = await response.json()
    credentials.value = result.Credentials || ''
    const reset = ['login', 'logout', 'password', 'admin/finish', 'manager/create'].includes(path)
    await loadPage(reset ? '' : tab.value)
    notify(path === 'password' ? 'Пароль изменён. Войди заново.' : result.Message)
    return true
  } catch (error) {
    notify(error.message)
    return false
  } finally {
    busy.value = false
  }
}

export function date(value) {
  if (!value) return 'Нет абонемента'
  return new Date(value.slice(0, 10) + 'T12:00:00').toLocaleDateString('ru-RU', {
    day: 'numeric', month: 'long', year: 'numeric'
  })
}

export function initials(name) {
  return name.trim().split(/\s+/).slice(0,2).map(s => s[0]).join('').toUpperCase()
}
