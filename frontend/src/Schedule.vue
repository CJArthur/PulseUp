<script setup>
import { ref, computed } from 'vue'
import { page, tab, navigate, send, busy, date, initials } from './club'
import Icon from './Icon.vue'
import ClassForm from './ClassForm.vue'

const admin = page.value.Me.Role === 'admin'
const creating = ref(false)
const attendees = ref([])
const search = ref('')
const dayOf = value => value.slice(0, 10)
const month = value => new Date(value + 'T12:00:00').toLocaleDateString('ru-RU',{month:'long',year:'numeric'})
const chosen = ref(dayOf(page.value.Classes?.find(c => !c.Past)?.Starts || page.value.Today))

// Используем календарные даты клуба, даже если на телефоне другой часовой пояс.
function shift(value, days) {
  const d = new Date(value + 'T00:00:00Z')
  d.setUTCDate(d.getUTCDate() + days)
  return d.toISOString().slice(0,10)
}
const first = ref(page.value.Today)
const week = computed(() => Array.from({ length:7 }, (_,i) => shift(first.value,i)))
function selectDay(day) {
  chosen.value = day
  first.value = shift(page.value.Today, 7 * Math.floor((Date.parse(day) - Date.parse(page.value.Today)) / 604800000))
}
const classes = computed(() => (page.value.Classes || []).filter(c => {
  if (tab.value === 'attendance') return c.Past
  if (tab.value === 'mine') return c.Mine
  if (tab.value === 'history') return true
  return !c.Past && dayOf(c.Starts) === chosen.value &&
    (c.Title+' '+c.Trainer).toLowerCase().includes(search.value.trim().toLowerCase())
}))
const historyLabels = {visited:'Посещение', missed:'Неявка', cancelled:'Отменено'}
const activityIcons = ['yoga','weights','heart','bolt']
function symbol(title) {
  if (/йог|стретч|растяж/i.test(title)) return 0
  if (/силов|бокс/i.test(title)) return 1
  if (/пилат/i.test(title)) return 2
  return 3
}
function availability(c) {
  if (c.Conflict) return 'Уже есть занятие в это время'
  if (!c.Allowed) return 'Нужен абонемент на эту дату'
  if (!c.Free) return 'Свободных мест нет'
  return ''
}
async function created(values) {
  if (await send('admin/create', values)) {
    creating.value = false
    selectDay(dayOf(values.get('starts')))
    search.value = ''
  }
}
function cancel(c) {
  if (confirm(admin?'Отменить занятие для всех участников?':'Отменить свою запись?')) {
    send(admin?'admin/cancel':'client/cancel', {id:c.ID})
  }
}
function finish(event) {
  if (confirm('Завершить учёт? Все без отметки получат статус «Не пришёл».')) {
    send('admin/finish',new FormData(event.target))
  }
}
</script>

<template>
  <template v-if="tab==='trainers'">
    <h1>Тренеры клуба</h1>
    <p>О персональных тренировках можно договориться напрямую.</p>
    <div class="cards">
      <article v-for="person in page.Trainers" :key="person.ID" class="panel">
        <span class="avatar">{{ initials(person.Name) }}</span>
        <h2>{{ person.Name }}</h2><p>{{ person.Speciality }}</p>
        <a class="line" :href="'tel:'+person.Phone.replace(/[ ()-]/g,'')"><Icon name="phone"/>{{ person.Phone }}</a>
      </article>
    </div>
  </template>
  <section v-else-if="page.Selected && admin">
    <button class="link" @click="navigate(tab)"><Icon name="back"/>К расписанию</button>
    <h1>{{ page.Selected.Title }}</h1>
    <p>{{ date(page.Selected.Starts) }} · {{ page.Selected.Starts.slice(11) }} · {{ page.Selected.Trainer }}</p>
    <form class="panel" @submit.prevent="finish">
      <input type="hidden" name="id" :value="page.Selected.ID">
      <h2>Участники · {{ page.People?.length || 0 }}</h2>
      <label v-for="person in page.People" :key="person.ID" class="item">
        <span>{{ person.Name }}</span>
        <span v-if="page.Selected.Past"><input type="checkbox" name="present" :value="person.ID" v-model="attendees"> Пришёл</span>
        <span class="pill" v-else>Записан</span>
      </label>
      <p v-if="!page.People?.length">На это занятие пока нет записей.</p>
      <button v-if="page.Selected.Past" class="dark" :disabled="busy">Завершить учёт</button>
      <p v-else>Отметить посещения можно с начала занятия.</p>
    </form>
  </section>
  <template v-else>
    <div class="heading">
      <h1>{{ {mine:'Мои занятия',history:'История записей',attendance:'Учёт посещений'}[tab] || 'Расписание' }}</h1>
      <button v-if="admin" class="primary" @click="creating=true"><Icon name="plus"/>Добавить занятие</button>
      <span class="muted" v-else><Icon name="clock"/> Московское время</span>
    </div>
    <section v-if="!tab && !admin" class="pass">
      <div class="flex"><Icon name="card"/> Клубный абонемент
        <span v-if="page.Active" class="live">Активен</span>
      </div>
      <h2>{{ page.Active ? 'До ' + date(page.Me.Until) : 'Нет активного абонемента' }}</h2>
      <p>Тренажёрный зал и групповые занятия</p>
      <span class="live" v-if="page.Pending">Заявка у менеджера</span>
      <button class="primary" v-else @click="navigate('profile')">{{ page.Active ? 'Продлить' : 'Оформить' }} абонемент<Icon name="arrow"/></button>
    </section>
    <template v-if="!tab">
      <div class="heading calendar">
        <h2>{{ month(chosen) }}</h2>
        <div class="flex">
          <button class="icon" aria-label="Предыдущие семь дней" :disabled="first===page.Today" @click="selectDay(shift(first,-7))"><Icon name="back"/></button>
          <label class="picker"><Icon name="calendar"/>Выбрать дату<input aria-label="Выбрать дату" type="date" :min="page.Today" :value="chosen" @change="e => e.target.value >= page.Today && selectDay(e.target.value)"></label>
          <button class="icon" aria-label="Следующие семь дней" @click="selectDay(shift(first,7))"><Icon name="next"/></button>
        </div>
      </div>
      <div class="week">
        <button v-for="d in week" :key="d" :class="{selected:d===chosen}" :aria-pressed="d===chosen" @click="chosen=d">
          <small>{{ new Date(d+'T12:00:00').toLocaleDateString('ru-RU',{weekday:'short'}) }}</small>
          <b>{{ Number(d.slice(8)) }}</b>
          <i :class="{dot:page.Classes?.some(c=>!c.Past && dayOf(c.Starts)===d)}"></i>
        </button>
      </div>
      <div class="heading">
        <h2>Групповые занятия <span class="count">{{ classes.length }}</span></h2>
        <span class="search"><Icon name="search"/><input type="search" v-model="search" placeholder="Занятие или тренер" aria-label="Поиск по расписанию"></span>
      </div>
    </template>
    <div v-if="tab==='history'" class="panel">
      <div v-for="(c,i) in classes" :key="i" class="item"><b>{{ c.Title }}</b><span>{{ date(c.Starts) }} · {{ c.Starts.slice(11) }}</span><span>{{ historyLabels[c.Status] }}</span></div>
      <p v-if="!classes.length">Здесь появятся завершённые и отменённые записи.</p>
    </div>
    <template v-else>
      <article v-for="c in classes" :key="c.ID" class="workout">
        <div class="timing"><b>{{ c.Starts.slice(11) }}</b><small>{{ tab ? date(c.Starts) + ' · ' : '' }}{{ c.Duration }} мин</small></div>
        <div class="activity">
          <span :class="'tile t'+symbol(c.Title)"><Icon :name="activityIcons[symbol(c.Title)]"/></span>
          <div><b>{{ c.Title }}</b><small>{{ c.Trainer }}</small></div>
        </div>
        <div class="places">
          <span>{{ c.Past ? 'Записано: ' + (c.Capacity-c.Free) : c.Free + ' из ' + c.Capacity + ' мест' }}</span>
          <progress :max="c.Capacity" :value="c.Capacity-c.Free" aria-label="Занято мест"></progress>
        </div>
        <div class="controls">
          <template v-if="admin">
            <button class="dark" @click="navigate(tab,c.ID)">{{ c.Past?'Посещения':'Участники' }}</button>
            <button v-if="!c.Past" class="icon" title="Отменить занятие" aria-label="Отменить занятие" @click="cancel(c)"><Icon name="close"/></button>
          </template>
          <button v-else-if="c.Mine" class="line" @click="cancel(c)"><Icon name="check"/>Отменить запись</button>
          <small v-else-if="availability(c)">{{ availability(c) }}</small>
          <button v-else class="dark" :disabled="busy" @click="send('client/book',{id:c.ID})">Записаться<Icon name="plus"/></button>
        </div>
      </article>
      <section v-if="!classes.length" class="panel empty">
        <h2>{{ search ? 'Ничего не найдено' : tab==='attendance' ? 'Все посещения учтены' : tab==='mine' ? 'Нет предстоящих записей' : 'На этот день занятий нет' }}</h2>
        <button v-if="!tab && !search" class="line" @click="selectDay(shift(chosen,1))">Следующий день <Icon name="next"/></button>
        <button v-if="tab==='mine'" class="line" @click="navigate('')">Открыть расписание</button>
      </section>
    </template>
  </template>
  <ClassForm v-if="creating && admin" @close="creating=false" @create="created"/>
</template>
