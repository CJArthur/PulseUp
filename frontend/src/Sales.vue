<script setup>
import { ref, computed } from 'vue'
import { page, send, busy, date, tab } from './club'
import Icon from './Icon.vue'

const search = ref('')
const creating = ref(false)
const filtered = computed(() => (page.value.Clients || []).filter(c =>
  (c.Name + ' ' + c.Login).toLowerCase().includes(search.value.trim().toLowerCase())
))
async function create(event) {
  if (await send('manager/create', new FormData(event.target))) {
    search.value = ''
    creating.value = false
  }
}
function sell(client) {
  if (confirm('Подтвердить оплату 3 500 ₽ за 30 дней для клиента «' + client.Name + '»?')) {
    send('manager/sell', { id:client.ID, operation:client.Operation })
  }
}
</script>

<template>
  <div class="heading">
    <h1>{{ {requests:'Заявки на продление', payments:'История продаж'}[tab] || 'Клиенты' }}</h1>
    <button class="primary" @click="creating=true"><Icon name="plus"/>Новый клиент</button>
  </div>
  <section class="stats">
    <article><small>Заявки на продление</small><h2>{{ page.Requests }}</h2></article>
    <article><small>Оплаты за всё время</small><h2>{{ page.Total.toLocaleString('ru-RU') }} ₽</h2></article>
    <article><small>Посещения за всё время</small><h2>{{ page.Visits }}</h2></article>
  </section>
  <section class="panel" v-if="tab==='payments'">
    <div class="item" v-for="(p,i) in page.Payments" :key="i">
      <div><b>{{ p.Name }}</b><small>{{ date(p.Date) }} · {{ p.Date.slice(11) }}</small></div>
      <span>До {{ date(p.End) }}</span><b>{{ p.Amount }} ₽</b>
    </div>
    <p v-if="!page.Payments?.length">Пока нет оплаченных абонементов.</p>
  </section>
  <section class="panel" v-else>
    <div class="heading"><h2>Абонементы</h2>
      <input type="search" aria-label="Поиск клиентов" placeholder="Поиск по имени или логину" v-model="search">
    </div>
    <div v-for="c in filtered" :key="c.ID" class="item">
      <div><b>{{ c.Name }}</b><small>{{ c.Login }}</small></div>
      <div>{{ c.Until ? (c.Until < page.Today ? 'Истёк ' : 'До ') + date(c.Until) : 'Нет абонемента' }}
        <small v-if="c.Pending" class="pill">Заявка на продление</small>
      </div>
      <button class="dark" :disabled="busy" @click="sell(c)">{{ c.Until?'Продлить':'Оформить' }} · 3 500 ₽</button>
    </div>
    <p v-if="!filtered.length">{{ search ? 'Совпадений нет' : 'Заявок пока нет' }}</p>
  </section>
  <div v-if="creating" class="overlay" @click.self="creating=false" @keydown.esc="creating=false">
    <form class="panel compact" @submit.prevent="create">
      <h2>Новый клиент</h2>
      <label>ФИО<input name="name" placeholder="Имя и фамилия" required minlength="2" maxlength="80"></label>
      <button class="dark" :disabled="busy">Создать и выдать доступ</button>
      <button type="button" @click="creating=false">Отмена</button>
    </form>
  </div>
</template>
