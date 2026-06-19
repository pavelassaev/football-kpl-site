// Виртуальный помощник «Дос» — клиентская часть.
// Отправляет вопрос на сервер (POST /assistant) и показывает ответ.
// Поддерживает голосовой ввод (Web Speech API), если он доступен в браузере.
(function () {
  var root = document.getElementById('qpl-assistant');
  if (!root) return;

  var uiLang = root.dataset.lang || 'ru';
  var launcher = document.getElementById('qaLauncher');
  var closeBtn = document.getElementById('qaClose');
  var body = document.getElementById('qaBody');
  var chipsBox = document.getElementById('qaChips');
  var form = document.getElementById('qaForm');
  var input = document.getElementById('qaText');
  var mic = document.getElementById('qaMic');
  var greeted = false;
  var lastLang = uiLang;

  // Локализованные строки интерфейса виджета
  var T = {
    ru: {
      greet: 'Здравствуйте! Я <b>Дос</b> — виртуальный помощник QPL. Подскажу таблицу, матчи, билеты и бомбардиров, сравню команды и оценю шансы на матч. Чем могу помочь?',
      chips: ['Турнирная таблица', 'Ближайший матч', 'Билеты', 'Кто фаворит?'],
      err: 'Упс, не получилось ответить. Попробуйте ещё раз.',
      listening: 'Слушаю…', voiceNo: 'Голосовой ввод не поддерживается этим браузером.'
    },
    kz: {
      greet: 'Сәлеметсіз бе! Мен <b>Дос</b> — QPL виртуалды көмекшісімін. Кесте, матчтар, билеттер мен голшыларды айтып беремін, командаларды салыстырамын. Немен көмектесейін?',
      chips: ['Турнирлік кесте', 'Жақын матч', 'Билеттер', 'Кім фаворит?'],
      err: 'Кешіріңіз, жауап бере алмадым. Қайталап көріңіз.',
      listening: 'Тыңдап тұрмын…', voiceNo: 'Бұл браузер дауыспен енгізуді қолдамайды.'
    },
    en: {
      greet: 'Hello! I am <b>Dos</b>, the QPL virtual assistant. I can help with standings, fixtures, tickets and top scorers, compare teams and estimate match odds. How can I help?',
      chips: ['Standings', 'Next match', 'Tickets', 'Who is the favorite?'],
      err: 'Oops, something went wrong. Please try again.',
      listening: 'Listening…', voiceNo: 'Voice input is not supported by this browser.'
    }
  };
  function tr(lang) { return T[lang] || T.ru; }

  function openPanel() {
    root.dataset.open = 'true';
    if (!greeted) greet();
    setTimeout(function () { input.focus(); }, 150);
  }
  function closePanel() { root.dataset.open = 'false'; }

  launcher.addEventListener('click', function () {
    root.dataset.open === 'true' ? closePanel() : openPanel();
  });
  closeBtn.addEventListener('click', closePanel);

  function scrollDown() { body.scrollTop = body.scrollHeight; }

  function bubble(html, who) {
    var b = document.createElement('div');
    b.className = 'qa-msg qa-' + who;
    b.innerHTML = html;
    body.appendChild(b);
    scrollDown();
    return b;
  }

  function renderChips(list) {
    chipsBox.innerHTML = '';
    (list || []).forEach(function (c) {
      var el = document.createElement('button');
      el.className = 'qa-chip';
      el.type = 'button';
      el.textContent = c;
      el.addEventListener('click', function () { send(c); });
      chipsBox.appendChild(el);
    });
  }

  function typing() {
    var t = document.createElement('div');
    t.className = 'qa-msg qa-bot qa-typing';
    t.innerHTML = '<span></span><span></span><span></span>';
    body.appendChild(t);
    scrollDown();
    return t;
  }

  function greet() {
    greeted = true;
    var s = tr(uiLang);
    bubble(s.greet, 'bot');
    renderChips(s.chips);
  }

  function escapeHtml(s) {
    return s.replace(/[&<>"']/g, function (c) {
      return { '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' }[c];
    });
  }

  function send(text) {
    text = (text || '').trim();
    if (!text) return;
    bubble(escapeHtml(text), 'user');
    renderChips([]);
    input.value = '';
    var t = typing();

    fetch('/assistant', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ message: text })
    })
      .then(function (r) { return r.json(); })
      .then(function (d) {
        t.remove();
        if (d.lang) lastLang = d.lang;
        bubble(d.reply || '…', 'bot');
        renderChips(d.chips);
      })
      .catch(function () {
        t.remove();
        bubble(tr(lastLang).err, 'bot');
        renderChips(tr(lastLang).chips);
      });
  }

  form.addEventListener('submit', function (e) {
    e.preventDefault();
    send(input.value);
  });

  // ---------- Голосовой ввод (Web Speech API) ----------
  var SR = window.SpeechRecognition || window.webkitSpeechRecognition;
  if (!SR) {
    if (mic) mic.style.display = 'none';
  } else if (mic) {
    var rec = new SR();
    var langMap = { ru: 'ru-RU', kz: 'kk-KZ', en: 'en-US' };
    rec.lang = langMap[lastLang] || 'ru-RU';
    rec.interimResults = false;
    rec.maxAlternatives = 1;
    var listening = false;

    mic.addEventListener('click', function () {
      if (listening) { rec.stop(); return; }
      rec.lang = langMap[lastLang] || 'ru-RU';
      try { rec.start(); } catch (e) { /* уже запущено */ }
    });

    rec.addEventListener('start', function () {
      listening = true;
      root.classList.add('qa-listening');
      input.placeholder = tr(lastLang).listening;
    });
    rec.addEventListener('end', function () {
      listening = false;
      root.classList.remove('qa-listening');
      input.placeholder = '';
    });
    rec.addEventListener('result', function (e) {
      var said = e.results[0][0].transcript;
      if (said) send(said);
    });
    rec.addEventListener('error', function () {
      listening = false;
      root.classList.remove('qa-listening');
    });
  }
})();
