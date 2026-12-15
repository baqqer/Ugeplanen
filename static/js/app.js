document.addEventListener('DOMContentLoaded', () => {
  // Automatic device detection: phones get body.is-mobile, tablets get body.is-tablet,
  // desktop browsers get body.is-desktop.
  // Tablets are the primary target and must not get the phone layout.
  const detectDevice = () => {
    const ua = (navigator.userAgent || navigator.vendor || window.opera || '').toLowerCase();
    const touchPoints = navigator.maxTouchPoints || 0;
    const hasTouch = touchPoints > 0 || 'ontouchstart' in window;
    // Shortest physical screen side in CSS pixels, so the result doesn't change with orientation.
    const shortSide = Math.min(window.screen.width, window.screen.height);

    if (/iphone|ipod|windows phone|iemobile|blackberry|opera mini/.test(ua)) return 'phone';
    if (/ipad|tablet|playbook|silk|kindle/.test(ua)) return 'tablet';
    // iPadOS 13+ Safari reports a desktop Mac user agent, but Macs have no touch screen.
    if (/macintosh/.test(ua) && touchPoints > 1) return 'tablet';
    // Android phones include "Mobile" in the user agent, Android tablets don't.
    if (/android/.test(ua)) return /mobile/.test(ua) ? 'phone' : 'tablet';
    if (/mobile/.test(ua)) return 'phone';
    // Unknown touch devices: decide by screen size. Touch laptops have a fine pointer and stay desktop.
    if (hasTouch && window.matchMedia('(pointer: coarse)').matches) {
      return shortSide < 600 ? 'phone' : 'tablet';
    }
    return 'desktop';
  };

  const deviceType = detectDevice();
  if (deviceType === 'phone') {
    document.body.classList.add('is-mobile');
  } else if (deviceType === 'tablet') {
    document.body.classList.add('is-tablet');
  } else {
    // Desktop browsers get the tablet look too (larger rows, buttons and circles),
    // but keep the week grid and its layout setting.
    document.body.classList.add('is-desktop');
  }

  // Initialize Toast Helper
  const showToast = (message) => {
    let toast = document.getElementById('toast');
    if (!toast) {
      toast = document.createElement('div');
      toast.id = 'toast';
      toast.className = 'toast';
      document.body.appendChild(toast);
    }
    toast.textContent = message;
    toast.classList.add('show');
    setTimeout(() => {
      toast.classList.remove('show');
    }, 3000);
  };

  // --- DASHBOARD INTERACTION ---
  // Dashboard header: the motivational message and completion circles sit
  // between the title and the buttons when everything fits at full size. When
  // it doesn't (the title or message would be cut off, the message would be
  // narrower than 9rem, or the row overflows), the header gets .is-wrapped and
  // they move to a row of their own below.
  // Phone and tablet browsers fire resize while the page scrolls, as their toolbars
  // slide in and out. These layouts depend on the width only, so they are redone
  // only when it changes: measuring mid-scroll relaid the page under the finger.
  const onWidthChange = (fn) => {
    let width = window.innerWidth;
    window.addEventListener('resize', () => {
      if (window.innerWidth === width) return;
      width = window.innerWidth;
      fn();
    });
  };

  const headerStatus = document.querySelector('header .header-status');
  const fitHeader = () => {
    if (!headerStatus) return;
    const header = headerStatus.closest('header');
    header.classList.remove('is-wrapped');
    const title = header.querySelector('.header-title-text');
    const msg = headerStatus.querySelector('.motivation');
    // The circles never shrink on the header row, so with too little room they
    // stick out of .header-status (over the title) instead of making it scroll.
    const statusBox = headerStatus.getBoundingClientRect();
    const sticksOut = [...headerStatus.children].some(el => {
      const box = el.getBoundingClientRect();
      return box.left < statusBox.left - 1 || box.right > statusBox.right + 1;
    });
    const tooTight = sticksOut || header.scrollWidth > header.clientWidth + 1 ||
      (title && title.scrollWidth > title.clientWidth + 1) ||
      (msg && (msg.clientWidth < 144 || msg.scrollHeight > msg.clientHeight + 1));
    header.classList.toggle('is-wrapped', !!tooTight);
  };
  fitHeader();
  onWidthChange(fitHeader);
  if (document.fonts && document.fonts.ready) document.fonts.ready.then(fitHeader);

  // Motivational message: cycles to the next one every 15 minutes while the
  // page stays open. The messages come in a shuffled order, and every one is
  // shown once before any repeats. A tablet that slept or a background tab
  // (where timers are throttled) catches up as soon as it is checked again.
  const MOTIVATION_EVERY = 15 * 60 * 1000;
  const motivation = document.querySelector('header .motivation');
  if (motivation) {
    const text = motivation.querySelector('.motivation-text');
    let messages = [];
    try { messages = JSON.parse(motivation.dataset.messages || '[]'); } catch (e) { messages = []; }
    if (messages.length > 1) {
      let queue = [];
      const nextMessage = () => {
        if (queue.length === 0) {
          queue = messages.filter(m => m !== text.textContent);
          for (let i = queue.length - 1; i > 0; i--) {
            const j = Math.floor(Math.random() * (i + 1));
            [queue[i], queue[j]] = [queue[j], queue[i]];
          }
        }
        return queue.shift();
      };
      let lastChange = Date.now();
      const maybeChange = () => {
        if (Date.now() - lastChange < MOTIVATION_EVERY) return;
        lastChange = Date.now();
        const next = nextMessage();
        motivation.classList.add('is-changing');
        setTimeout(() => {
          text.textContent = next;
          fitHeader();
          motivation.classList.remove('is-changing');
        }, 400);
      };
      setInterval(maybeChange, 30 * 1000);
      document.addEventListener('visibilitychange', () => {
        if (document.visibilityState === 'visible') maybeChange();
      });
    }
  }

  // A dashboard left open (a wall tablet) reloads once the server's date moves
  // on, so it shows the new day and, on Monday, the new week instead of
  // letting ticks land in a week that is over. Checked every minute and when
  // the page becomes visible; never while someone is typing.
  const todayKey = document.body.dataset.todayKey;
  if (todayKey) {
    const checkNewDay = async () => {
      const active = document.activeElement;
      if (active && ['INPUT', 'TEXTAREA', 'SELECT'].includes(active.tagName)) return;
      try {
        const res = await fetch('/api/today', { cache: 'no-store' });
        if (!res.ok) return;
        const data = await res.json();
        if (data.date && data.date !== todayKey) window.location.reload();
      } catch (e) { /* offline: try again later */ }
    };
    setInterval(checkNewDay, 60 * 1000);
    document.addEventListener('visibilitychange', () => {
      if (document.visibilityState === 'visible') checkNewDay();
    });
  }

  // Completion widgets (header circles) count today's tasks; a toggle on today
  // (this week) moves the done count of the "all" widget and of the widget for the task's color.
  const completionWidgets = document.querySelector('.completion-widgets');
  const completionToday = completionWidgets ? completionWidgets.dataset.today : '';
  const updateCompletionWidgets = (taskItem, delta) => {
    if (!completionWidgets) return;
    if (taskItem.dataset.adhoc === 'true' && completionWidgets.dataset.includeAdhoc !== 'true') return;
    const color = taskItem.dataset.color || 'default';
    completionWidgets.querySelectorAll('.completion-widget').forEach(widget => {
      const key = widget.dataset.widget;
      if (key !== 'all' && key !== color) return;
      const total = parseInt(widget.dataset.total, 10) || 0;
      const done = Math.min(total, Math.max(0, (parseInt(widget.dataset.done, 10) || 0) + delta));
      const percent = total ? Math.floor(done * 100 / total) : 0;
      widget.dataset.done = done;
      widget.classList.toggle('is-complete', total > 0 && done === total);
      const info = `${widget.dataset.label}: ${done} / ${total} (${percent}%)`;
      widget.title = info;
      widget.setAttribute('aria-label', info);
      widget.querySelector('.completion-widget-value').textContent = percent + '%';
    });
  };

  const taskCheckboxes = document.querySelectorAll('.task-checkbox');
  taskCheckboxes.forEach(checkbox => {
    checkbox.addEventListener('change', async (e) => {
      const day = checkbox.dataset.day;
      const taskId = checkbox.dataset.taskId;
      const weekTarget = checkbox.dataset.weekTarget || "current";
      const done = checkbox.checked;
      const taskItem = checkbox.closest('.task-item');

      // Visual toggle feedback immediately for instant feedback
      if (done) {
        taskItem.classList.add('is-done');
      } else {
        taskItem.classList.remove('is-done');
      }
      if (weekTarget === 'current' && day === completionToday) updateCompletionWidgets(taskItem, done ? 1 : -1);

      try {
        const response = await fetch('/api/toggle-task', {
          method: 'POST',
          headers: {
            'Content-Type': 'application/json',
          },
          body: JSON.stringify({ day, task_id: taskId, done, week_target: weekTarget })
        });

        if (!response.ok) {
          throw new Error('Failed to update task status');
        }
      } catch (err) {
        console.error(err);
        showToast('Error: ' + err.message);
        // Revert visual toggle if API call fails
        checkbox.checked = !done;
        if (weekTarget === 'current' && day === completionToday) updateCompletionWidgets(taskItem, done ? -1 : 1);
        if (!done) {
          taskItem.classList.add('is-done');
        } else {
          taskItem.classList.remove('is-done');
        }
      }
    });
  });

  // A finger that starts on a task and then scrolls the page (or the swipe track)
  // must not tick the task. Browsers still send a click when the finger moved only
  // a few pixels, and the start of a quick flick is often that short, so a click
  // only counts as a tap when the pointer stayed within TAP_SLOP pixels and nothing
  // scrolled since it went down.
  const TAP_SLOP = 10;
  let press = null;
  document.addEventListener('pointerdown', (e) => {
    press = { x: e.clientX, y: e.clientY, moved: false };
  }, { capture: true, passive: true });
  document.addEventListener('pointermove', (e) => {
    if (press && Math.hypot(e.clientX - press.x, e.clientY - press.y) > TAP_SLOP) press.moved = true;
  }, { capture: true, passive: true });
  document.addEventListener('pointercancel', () => {
    if (press) press.moved = true;
  }, { capture: true, passive: true });
  // Capture on document also sees the swipe track's own (non-bubbling) scroll events.
  document.addEventListener('scroll', () => {
    if (press) press.moved = true;
  }, { capture: true, passive: true });
  // Keyboard clicks (Enter/Space) come with no pointer press and always count.
  const wasTap = (e) => e.detail === 0 || !press || !press.moved;

  // Tapping anywhere on a task row toggles it, the checkbox included. The row does
  // the toggle itself and stops the label from passing the click on to its hidden
  // checkbox, so the checkbox never takes focus (a focused control makes the
  // browser scroll it into view) and a scroll that ends as a click is ignored.
  const taskItems = document.querySelectorAll('.task-item');
  taskItems.forEach(taskItem => {
    taskItem.addEventListener('click', (e) => {
      const checkbox = taskItem.querySelector('.task-checkbox');
      // A click on the checkbox itself (e.g. Space while it has keyboard focus) toggles natively.
      if (!checkbox || e.target === checkbox) return;
      // Leave buttons, links and form fields inside the row alone.
      if (e.target.closest('button, a, select, textarea, input')) return;
      e.preventDefault();
      if (!wasTap(e)) return;
      checkbox.checked = !checkbox.checked;
      checkbox.dispatchEvent(new Event('change'));
    });
  });

  // CSS picks the most days that fit side by side by width (--swipe-cols). If a
  // task title then can't be shown nicely (a word is wider than its column, or the
  // title runs past MAX_TITLE_LINES lines), show one day fewer, and again, until
  // every title fits or one day is left. Every day in the track is measured, so
  // scrolling never changes the count. Used by the swipe view and the desktop
  // horizontal week grid; returns the number of columns.
  const MAX_TITLE_LINES = 4;
  const measure = document.createElement('canvas').getContext('2d');
  const titleFits = (el) => {
    if (!el.getClientRects().length) return true; // not rendered
    const cs = getComputedStyle(el);
    const lineHeight = parseFloat(cs.lineHeight) || parseFloat(cs.fontSize) * 1.35;
    if (el.getBoundingClientRect().height > lineHeight * MAX_TITLE_LINES + 1) return false;
    measure.font = `${cs.fontStyle} ${cs.fontWeight} ${cs.fontSize} ${cs.fontFamily}`;
    const width = el.clientWidth;
    return el.textContent.split(/\s+/).every((word) => !word || measure.measureText(word).width <= width + 0.5);
  };
  const fitColumns = (track) => {
    track.style.removeProperty('--swipe-cols');
    let cols = parseInt(getComputedStyle(track).getPropertyValue('--swipe-cols'), 10) || 1;
    // Never more columns than days, so a short grid (e.g. 3 days) fills the width.
    cols = Math.max(1, Math.min(cols, track.children.length));
    track.style.setProperty('--swipe-cols', String(cols));
    const titles = Array.from(track.querySelectorAll('.task-title'));
    while (cols > 1 && !titles.every(titleFits)) {
      cols -= 1;
      track.style.setProperty('--swipe-cols', String(cols));
    }
    return cols;
  };

  // Swipe view (phones and tablets): CSS decides how many days fit side by side
  // (at most 5) and scroll snap does the paging. The tabs of the days on screen are
  // highlighted and follow the swipe; tapping a tab off screen scrolls to its day.
  const swipeDays = document.getElementById('week-swipe');
  const body = document.body.classList;
  if (swipeDays && (body.contains('is-mobile') || body.contains('is-tablet'))) {
    const track = swipeDays.querySelector('.swipe-day-track');
    const tabs = Array.from(swipeDays.querySelectorAll('.swipe-day-tab'));
    const cards = Array.from(track.children);
    const storeKey = 'ugeplanen.swipeDay';
    let first = 0;

    // How many cards are on screen: the track width over one card plus the gap.
    const visibleCount = () => {
      if (cards.length < 2) return 1;
      const step = cards[1].offsetLeft - cards[0].offsetLeft;
      return step > 0 ? Math.max(1, Math.round((track.clientWidth + step - cards[0].offsetWidth) / step)) : 1;
    };

    const update = () => {
      // The card that starts closest to the track's left edge is the first one shown.
      // The track is position: relative, so offsetLeft is measured from its start.
      let best = 0;
      let bestDist = Infinity;
      cards.forEach((card, i) => {
        const dist = Math.abs(card.offsetLeft - track.scrollLeft);
        if (dist < bestDist) {
          best = i;
          bestDist = dist;
        }
      });
      first = best;
      const last = first + visibleCount() - 1;
      tabs.forEach((tab, i) => {
        const on = i >= first && i <= last;
        tab.classList.toggle('is-active', on);
        if (on) tab.setAttribute('aria-current', 'true');
        else tab.removeAttribute('aria-current');
      });
      try {
        sessionStorage.setItem(storeKey, String(first));
      } catch (e) { /* storage unavailable */ }
    };

    const scrollToDay = (index, smooth) => {
      const card = cards[index];
      if (!card) return;
      track.scrollTo({ left: card.offsetLeft, behavior: smooth ? 'smooth' : 'auto' });
    };

    const fitDays = () => {
      swipeDays.dataset.days = String(fitColumns(track));
    };

    track.addEventListener('scroll', update, { passive: true });
    onWidthChange(() => {
      fitDays();
      update();
    });
    tabs.forEach((tab, i) => tab.addEventListener('click', () => {
      // A day already on screen stays put; one off screen is scrolled into view.
      if (i >= first && i < first + visibleCount()) return;
      scrollToDay(i < first ? i : i - visibleCount() + 1, true);
    }));

    // A reload (e.g. after adding a task) keeps the days that were open; any other
    // visit starts on today.
    let restore = 0;
    try {
      const nav = performance.getEntriesByType('navigation')[0];
      if (nav && nav.type === 'reload') restore = parseInt(sessionStorage.getItem(storeKey), 10) || 0;
      sessionStorage.removeItem(storeKey);
    } catch (e) { /* storage or timing API unavailable */ }
    fitDays();
    if (restore > 0) scrollToDay(restore, false);
    update();
    // Web fonts change text widths; measure again once they are in.
    if (document.fonts && document.fonts.ready) {
      document.fonts.ready.then(() => {
        fitDays();
        update();
      });
    }
  }

  // Horizontal week grid on desktop: as many days side by side as fit, the same
  // sums as the swipe view (fitColumns), and the rest reached by scrolling
  // sideways or with the arrow buttons. The week with today starts on today.
  if (body.contains('is-desktop')) {
    document.querySelectorAll('.week-scroll').forEach((wrap) => {
      const grid = wrap.querySelector('.week-grid.desktop-horizontal');
      if (!grid) return;
      const prev = wrap.querySelector('.week-arrow-prev');
      const next = wrap.querySelector('.week-arrow-next');
      const cards = Array.from(grid.children);
      const updateArrows = () => {
        const max = grid.scrollWidth - grid.clientWidth;
        prev.hidden = grid.scrollLeft <= 1;
        next.hidden = grid.scrollLeft >= max - 1;
      };
      const step = () => (cards.length > 1 ? cards[1].offsetLeft - cards[0].offsetLeft : grid.clientWidth);
      const visible = () => Math.max(1, Math.round((grid.clientWidth + step() - (cards[0] ? cards[0].offsetWidth : 0)) / step()));
      const page = (dir) => grid.scrollBy({ left: dir * step() * visible(), behavior: 'smooth' });
      prev.addEventListener('click', () => page(-1));
      next.addEventListener('click', () => page(1));
      // The first day to show: today to begin with, then whichever day the user
      // scrolled to (the card that starts closest to the left edge). A new column
      // count changes every card's width, so fit() scrolls back to that day.
      const todayCard = grid.querySelector('.day-card.is-today');
      let anchor = Math.max(0, cards.indexOf(todayCard));
      let fitting = false;
      grid.addEventListener('scroll', () => {
        updateArrows();
        if (fitting) return;
        let best = 0;
        cards.forEach((card, i) => {
          if (Math.abs(card.offsetLeft - grid.scrollLeft) < Math.abs(cards[best].offsetLeft - grid.scrollLeft)) best = i;
        });
        anchor = best;
      }, { passive: true });
      const fit = () => {
        if (!grid.getClientRects().length || !cards.length) return; // folded away
        fitting = true;
        fitColumns(grid);
        grid.scrollLeft = cards[anchor].offsetLeft;
        updateArrows();
        requestAnimationFrame(() => { fitting = false; });
      };
      fit();
      onWidthChange(fit);
      const details = wrap.closest('details');
      if (details) details.addEventListener('toggle', fit);
      if (document.fonts && document.fonts.ready) document.fonts.ready.then(fit);
    });
  }

  // Next week is folded away by default; remember the choice on this device
  const nextWeek = document.getElementById('week-next');
  if (nextWeek && nextWeek.tagName === 'DETAILS') {
    const key = 'ugeplanen.nextWeekOpen';
    try {
      nextWeek.open = localStorage.getItem(key) === '1';
    } catch (e) { /* storage unavailable */ }
    nextWeek.addEventListener('toggle', () => {
      try {
        localStorage.setItem(key, nextWeek.open ? '1' : '0');
      } catch (e) { /* storage unavailable */ }
    });
  }

  // Time fields (dashboard quick-add and edit forms, template editor rows).
  // Apple devices (iPhone, iPad, Mac) get a native time input, which opens the
  // system time picker. Everything else keeps the typed field, which is checked
  // and tidied to HH:MM. A red cross clears a time once one is set.
  const isApple = /iphone|ipad|ipod|macintosh/i.test(navigator.userAgent || '');

  // Same rules as normalizeTime in main.go: "8", "830", "8.30", "08:30" -> "08:30".
  // Returns '' for an empty time and null for something that isn't a time.
  const normalizeTime = (value) => {
    const s = (value || '').trim();
    if (!s) return '';
    const m = /^(\d{1,2})(?:[:.]?(\d{2}))?$/.exec(s);
    if (!m) return null;
    const h = parseInt(m[1], 10);
    const min = m[2] ? parseInt(m[2], 10) : 0;
    if (h > 23 || min > 59) return null;
    return String(h).padStart(2, '0') + ':' + String(min).padStart(2, '0');
  };

  const setupTimeField = (field) => {
    let timeInput = field.querySelector('.quick-add-time');

    // A saved time that isn't a real time (from before times were checked)
    // keeps the typed field, so it shows as invalid instead of vanishing.
    const startTime = normalizeTime(timeInput.value);
    if (isApple && startTime !== null) {
      const native = document.createElement('input');
      native.type = 'time';
      native.className = timeInput.className;
      native.setAttribute('aria-label', timeInput.getAttribute('aria-label') || '');
      native.value = startTime;
      timeInput.replaceWith(native);
      timeInput = native;
      field.classList.add('has-native-time');
    }

    const clearBtn = field.querySelector('.btn-clear-time');
    const update = () => {
      field.classList.toggle('has-time', timeInput.value.trim() !== '');
    };
    const markInvalid = (invalid) => {
      field.classList.toggle('is-invalid', invalid);
      if (invalid) {
        timeInput.setAttribute('aria-invalid', 'true');
      } else {
        timeInput.removeAttribute('aria-invalid');
      }
    };

    timeInput.addEventListener('input', () => {
      markInvalid(false);
      update();
    });
    timeInput.addEventListener('change', update);
    if (timeInput.type !== 'time') {
      timeInput.addEventListener('blur', () => {
        const t = normalizeTime(timeInput.value);
        if (t === null) {
          markInvalid(true);
        } else {
          timeInput.value = t;
          update();
        }
      });
    }
    if (clearBtn) {
      clearBtn.addEventListener('click', (e) => {
        e.preventDefault();
        timeInput.value = '';
        markInvalid(false);
        update();
      });
    }

    // Lets the form's submit and reset reach the right element and checks
    field.checkTime = () => {
      const t = normalizeTime(timeInput.value);
      markInvalid(t === null);
      if (t !== null) timeInput.value = t;
      update();
      return t;
    };
    field.clearTime = () => {
      timeInput.value = '';
      markInvalid(false);
      update();
    };
    field.setTime = (value) => {
      timeInput.value = value || '';
      markInvalid(false);
      update();
    };
    update();
    if (startTime === null) markInvalid(true);
  };
  document.querySelectorAll('.quick-add-time-field').forEach(setupTimeField);

  // Dashboard Quick-Add Form Toggle
  const resetQuickAddForm = (form) => {
    form.querySelectorAll('.quick-add-title').forEach(input => { input.value = ''; });
    const timeField = form.querySelector('.quick-add-time-field');
    if (timeField && timeField.clearTime) timeField.clearTime();
    const defaultColor = form.querySelector('.quick-add-colors input[value="default"]');
    if (defaultColor) defaultColor.checked = true;
    const adhoc = form.querySelector('.quick-add-kind input[value="adhoc"]');
    if (adhoc) {
      adhoc.checked = true;
      adhoc.dispatchEvent(new Event('change'));
    }
  };

  const closeQuickAddForm = (form) => {
    resetQuickAddForm(form);
    form.hidden = true;
  };

  const toggleQuickAddButtons = document.querySelectorAll('.btn-toggle-quick-add');
  toggleQuickAddButtons.forEach(btn => {
    btn.addEventListener('click', (e) => {
      e.stopPropagation();
      const card = btn.closest('.day-card');
      const form = card.querySelector('.quick-add-task-form');
      const titleInput = form.querySelector('.quick-add-title');

      if (form.hidden) {
        // Only one quick-add form is open at a time
        document.querySelectorAll('.quick-add-task-form').forEach(f => {
          if (!f.hidden) closeQuickAddForm(f);
        });
        setEditMode(card, false);
        form.hidden = false;
        if (titleInput) titleInput.focus();
      } else {
        closeQuickAddForm(form);
      }
    });
  });

  document.querySelectorAll('.quick-add-task-form').forEach(form => {
    const titleInput = form.querySelector('.quick-add-title');
    const toggleBtn = form.closest('.day-card').querySelector('.btn-toggle-quick-add');

    // "Only this day" or "Every <weekday>": the title placeholder says which
    form.querySelectorAll('.quick-add-kind input').forEach(radio => {
      radio.addEventListener('change', () => {
        if (radio.checked && titleInput) titleInput.placeholder = radio.dataset.placeholder;
      });
    });

    const cancel = () => {
      closeQuickAddForm(form);
      if (toggleBtn) toggleBtn.focus();
    };

    const cancelBtn = form.querySelector('.btn-quick-cancel');
    if (cancelBtn) cancelBtn.addEventListener('click', cancel);

    form.addEventListener('keydown', (e) => {
      if (e.key === 'Escape') {
        e.preventDefault();
        cancel();
      }
    });
  });

  // Dashboard edit mode: the pencil in a day's header lets you tap a task to
  // edit or delete it. Changes apply to that day only; the template editor
  // changes every week.
  const closeTaskEditor = (card) => {
    const form = card.querySelector('.task-edit-form');
    if (form) form.hidden = true;
    card.querySelectorAll('.task-item.is-being-edited').forEach(li => li.classList.remove('is-being-edited'));
  };

  const setEditMode = (card, on) => {
    card.classList.toggle('is-editing', on);
    const btn = card.querySelector('.btn-toggle-edit');
    if (btn) btn.setAttribute('aria-pressed', on ? 'true' : 'false');
    if (!on) closeTaskEditor(card);
  };

  document.querySelectorAll('.btn-toggle-edit').forEach(btn => {
    btn.addEventListener('click', (e) => {
      e.stopPropagation();
      const card = btn.closest('.day-card');
      const on = !card.classList.contains('is-editing');
      if (on) {
        const quickAdd = card.querySelector('.quick-add-task-form');
        if (quickAdd && !quickAdd.hidden) closeQuickAddForm(quickAdd);
      }
      setEditMode(card, on);
    });
  });

  const openTaskEditor = (card, li) => {
    const form = card.querySelector('.task-edit-form');
    if (!form) return;
    closeTaskEditor(card);
    li.classList.add('is-being-edited');
    form.dataset.taskId = li.dataset.taskId;
    form.querySelector('.task-edit-title').value = li.dataset.title || '';
    const color = form.querySelector(`.quick-add-colors input[value="${li.dataset.color || 'default'}"]`)
      || form.querySelector('.quick-add-colors input[value="default"]');
    if (color) color.checked = true;
    const timeField = form.querySelector('.quick-add-time-field');
    if (timeField && timeField.setTime) timeField.setTime(li.dataset.time);
    form.hidden = false;
    form.querySelector('.task-edit-title').focus();
  };

  document.querySelectorAll('.day-card .task-list').forEach(list => {
    // Capture phase, so in edit mode a tap opens the editor instead of ticking the task
    list.addEventListener('click', (e) => {
      const card = list.closest('.day-card');
      if (!card.classList.contains('is-editing')) return;
      const li = e.target.closest('.task-item');
      if (!li) return;
      e.preventDefault();
      e.stopPropagation();
      if (wasTap(e)) openTaskEditor(card, li);
    }, true);
  });

  document.querySelectorAll('.task-edit-form').forEach(form => {
    const card = form.closest('.day-card');
    const saveBtn = form.querySelector('.btn-task-save');
    const day = saveBtn.dataset.day;
    const weekTarget = saveBtn.dataset.weekTarget || 'current';
    const titleInput = form.querySelector('.task-edit-title');
    const timeField = form.querySelector('.quick-add-time-field');

    const send = async (url, body) => {
      try {
        const response = await fetch(url, {
          method: 'POST',
          headers: { 'Content-Type': 'application/json' },
          body: JSON.stringify(body)
        });
        if (!response.ok) throw new Error('Failed to save task');
        window.location.reload();
      } catch (err) {
        console.error(err);
        showToast('Error: ' + err.message);
      }
    };

    const save = () => {
      const title = titleInput.value.trim();
      if (!title) {
        titleInput.focus();
        return;
      }
      const time = timeField.checkTime();
      if (time === null) {
        showToast(timeField.dataset.invalidMsg);
        timeField.querySelector('.quick-add-time').focus();
        return;
      }
      const colorInput = form.querySelector('.quick-add-colors input:checked');
      send('/api/update-task', {
        day, week_target: weekTarget, task_id: form.dataset.taskId,
        title, time, color: colorInput ? colorInput.value : 'default'
      });
    };

    saveBtn.addEventListener('click', save);
    form.querySelector('.btn-task-edit-cancel').addEventListener('click', () => closeTaskEditor(card));
    form.querySelector('.btn-task-delete').addEventListener('click', () => {
      if (!confirm(form.dataset.confirmDelete || 'Delete this task?')) return;
      send('/api/delete-task', { day, week_target: weekTarget, task_id: form.dataset.taskId });
    });

    form.addEventListener('keydown', (e) => {
      if (e.key === 'Escape') {
        e.preventDefault();
        closeTaskEditor(card);
      } else if (e.key === 'Enter' && (e.target === titleInput || e.target.classList.contains('quick-add-time'))) {
        e.preventDefault();
        save();
      }
    });
  });

  // Forms that change a lot at once (such as resetting the week) ask first
  document.querySelectorAll('form[data-confirm]').forEach(form => {
    form.addEventListener('submit', (e) => {
      if (!confirm(form.dataset.confirm)) e.preventDefault();
    });
  });

  // Dashboard Quick-Add Tasks
  const quickAddButtons = document.querySelectorAll('.btn-quick-add');
  quickAddButtons.forEach(btn => {
    const card = btn.closest('.day-card');
    const timeField = card.querySelector('.quick-add-time-field');
    const titleInput = card.querySelector('.quick-add-title');
    const day = btn.dataset.day;
    const weekTarget = btn.dataset.weekTarget || "current";

    const submitQuickAdd = async () => {
      const title = titleInput.value.trim();
      const kind = card.querySelector('.quick-add-kind input:checked');
      const recurring = !!kind && kind.value === 'recurring';
      const colorInput = card.querySelector('.quick-add-colors input:checked');
      const color = colorInput ? colorInput.value : 'default';

      if (!title) {
        titleInput.focus();
        return;
      }

      const time = timeField.checkTime();
      if (time === null) {
        showToast(timeField.dataset.invalidMsg);
        timeField.querySelector('.quick-add-time').focus();
        return;
      }

      try {
        const response = await fetch('/api/add-task', {
          method: 'POST',
          headers: {
            'Content-Type': 'application/json',
          },
          body: JSON.stringify({ day, time, title, week_target: weekTarget, recurring, color })
        });

        if (!response.ok) {
          throw new Error('Failed to quick-add task');
        }

        // Clean inputs and reload page to render newly sorted list!
        timeField.clearTime();
        titleInput.value = '';
        window.location.reload();
      } catch (err) {
        console.error(err);
        showToast('Error: ' + err.message);
      }
    };

    btn.addEventListener('click', submitQuickAdd);

    // Enter in the title or the time adds the task
    [titleInput, timeField.querySelector('.quick-add-time')].forEach(input => {
      input.addEventListener('keypress', (e) => {
        if (e.key === 'Enter') {
          e.preventDefault();
          submitQuickAdd();
        }
      });
    });
  });

  // --- SHARED EDIT UTILITIES (For Week Editor & Template Editor) ---
  const editContainer = document.querySelector('.edit-container');
  if (editContainer) {
    let isDirty = false;
    let currentTaskToCopy = null;

    // Track modification to warn on leave
    const markDirty = () => {
      isDirty = true;
    };

    // Handle Warn on Leave
    window.addEventListener('beforeunload', (e) => {
      if (isDirty) {
        // Standard confirmation message
        e.preventDefault();
        e.returnValue = '';
      }
    });

    // Helper to generate unique IDs client-side
    const generateId = () => {
      return 'task_' + Date.now() + '_' + Math.random().toString(36).substr(2, 9);
    };

    // Color swatches in a row: each row's radios get their own group name
    let colorGroup = 0;
    const getRowColor = (tr) => {
      const checked = tr.querySelector('.input-color input:checked');
      return checked ? checked.value : 'default';
    };
    const setRowColor = (tr, color) => {
      const radio = tr.querySelector(`.input-color input[value="${color || 'default'}"]`)
        || tr.querySelector('.input-color input[value="default"]');
      if (radio) radio.checked = true;
    };

    // Task times use the same time field as the dashboard forms (setupTimeField):
    // the time picker on Apple devices, otherwise a typed time checked on blur.
    // Times are checked again before a copy or a save.
    const checkRowTime = (tr) => tr.querySelector('.quick-add-time-field').checkTime();
    const showInvalidTime = (tr) => {
      const field = tr.querySelector('.quick-add-time-field');
      showToast(field.dataset.invalidMsg || 'Invalid time');
      const input = field.querySelector('.input-time');
      input.focus();
      input.scrollIntoView({ block: 'center', behavior: 'smooth' });
    };

    // Helper to bind events to a task row (works for initial and dynamically added rows)
    const bindRowEvents = (tr) => {
      // Rows on the page were set up with the dashboard's fields; added rows now
      const timeField = tr.querySelector('.quick-add-time-field');
      if (!timeField.checkTime) setupTimeField(timeField);
      const clearTimeBtn = tr.querySelector('.btn-clear-time');
      if (clearTimeBtn) clearTimeBtn.addEventListener('click', markDirty);

      colorGroup += 1;
      tr.querySelectorAll('.input-color input').forEach(radio => {
        radio.name = `template-color-${colorGroup}`;
      });

      // 1. Mark dirty on input changes
      tr.querySelectorAll('input').forEach(input => {
        input.addEventListener('input', markDirty);
      });
      tr.querySelectorAll('.input-color input').forEach(radio => {
        radio.addEventListener('change', markDirty);
      });

      // 2. Delete button handler
      const delBtn = tr.querySelector('.btn-delete-task');
      if (delBtn) {
        delBtn.addEventListener('click', () => {
          markDirty();
          const tbody = tr.parentNode;
          tr.remove();
          if (tbody && tbody.children.length === 0) {
            tbody.innerHTML = `
              <tr class="no-tasks-row">
                <td colspan="4" class="no-tasks"></td>
              </tr>
            `;
            tbody.querySelector('.no-tasks').textContent = tbody.dataset.noTasksMsg;
          }
        });
      }

      // 3. Copy button handler
      const copyBtn = tr.querySelector('.btn-copy-task');
      if (copyBtn) {
        copyBtn.addEventListener('click', () => {
          const title = tr.querySelector('.input-title').value.trim();
          const color = getRowColor(tr);

          if (!title) {
            return; // Don't copy blank tasks
          }

          const time = checkRowTime(tr);
          if (time === null) {
            showInvalidTime(tr);
            return;
          }

          currentTaskToCopy = { time, title, color };

          // Update modal description
          const copyModalTaskDesc = document.getElementById('copy-modal-task-desc');
          if (copyModalTaskDesc) {
            copyModalTaskDesc.textContent = time ? `${time} - ${title}` : title;
          }

          // Reset modal checkboxes
          document.querySelectorAll('.modal-day-checkbox').forEach(cb => {
            cb.checked = false;
          });

          // Show modal
          const copyModal = document.getElementById('copy-modal');
          if (copyModal) {
            copyModal.style.display = 'flex';
          }
        });
      }
    };

    // Helper to create a new task row DOM element
    // New rows are cloned from <template id="task-row-template"> so they are translated
    const createTaskRow = (id, time, title, done, color) => {
      const tr = document.getElementById('task-row-template').content.firstElementChild.cloneNode(true);
      tr.dataset.id = id;
      tr.dataset.done = done ? 'true' : 'false';
      tr.dataset.color = color || 'default';
      tr.querySelector('.input-time').value = time || '';
      tr.querySelector('.input-title').value = title || '';
      bindRowEvents(tr);
      setRowColor(tr, color);
      return tr;
    };

    // Bind existing rows on page load
    document.querySelectorAll('.task-row').forEach(tr => {
      bindRowEvents(tr);
    });

    // Add Task Button
    const addButtons = document.querySelectorAll('.btn-add-task');
    addButtons.forEach(btn => {
      btn.addEventListener('click', () => {
        markDirty();
        const day = btn.dataset.day;
        const tbody = document.getElementById(`tasks-body-${day}`);
        const noTasksRow = tbody.querySelector('.no-tasks-row');
        if (noTasksRow) {
          noTasksRow.remove();
        }

        const newId = generateId();
        const tr = createTaskRow(newId, '', '', false);
        tbody.appendChild(tr);
      });
    });

    // Modal Action Bindings (Select All / Deselect All / Cancel / Copy)
    const copyModal = document.getElementById('copy-modal');
    if (copyModal) {
      const modalSelectAll = document.getElementById('modal-select-all');
      const modalDeselectAll = document.getElementById('modal-deselect-all');
      const modalCancelBtn = document.getElementById('modal-cancel-btn');
      const modalConfirmBtn = document.getElementById('modal-confirm-btn');

      modalSelectAll.addEventListener('click', () => {
        document.querySelectorAll('.modal-day-checkbox').forEach(cb => cb.checked = true);
      });

      modalDeselectAll.addEventListener('click', () => {
        document.querySelectorAll('.modal-day-checkbox').forEach(cb => cb.checked = false);
      });

      modalCancelBtn.addEventListener('click', () => {
        copyModal.style.display = 'none';
        currentTaskToCopy = null;
      });

      modalConfirmBtn.addEventListener('click', () => {
        if (!currentTaskToCopy) return;

        const checkedCheckboxes = document.querySelectorAll('.modal-day-checkbox:checked');
        if (checkedCheckboxes.length === 0) {
          copyModal.style.display = 'none';
          currentTaskToCopy = null;
          return;
        }

        checkedCheckboxes.forEach(cb => {
          const targetDay = cb.value;
          const tbody = document.getElementById(`tasks-body-${targetDay}`);
          if (tbody) {
            // Remove "No tasks" placeholder row if it exists
            const noTasksRow = tbody.querySelector('.no-tasks-row');
            if (noTasksRow) {
              noTasksRow.remove();
            }

            // Create new row
            const newId = generateId();
            const tr = createTaskRow(newId, currentTaskToCopy.time, currentTaskToCopy.title, false, currentTaskToCopy.color);
            tbody.appendChild(tr);
          }
        });

        copyModal.style.display = 'none';
        currentTaskToCopy = null;
        markDirty();
        showToast(modalConfirmBtn.dataset.successMsg || 'Task copied!');
      });
    }

    // Gather current inputs into WeekPlan structure
    const gatherWeekPlan = () => {
      const days = ['monday', 'tuesday', 'wednesday', 'thursday', 'friday', 'saturday', 'sunday'];
      const weekPlan = {};

      days.forEach(day => {
        const tbody = document.getElementById(`tasks-body-${day}`);
        const dayNameDa = tbody.dataset.nameDa;
        const dayNameEn = tbody.dataset.nameEn;
        const tasks = [];

        tbody.querySelectorAll('.task-row').forEach(row => {
          const time = row.querySelector('.input-time').value.trim();
          const title = row.querySelector('.input-title').value.trim();
          const color = getRowColor(row);
          const id = row.dataset.id;
          const done = row.dataset.done === 'true';

          if (title) { // Only save if there's a title
            tasks.push({ id, time, title, done, color });
          }
        });

        // Sort tasks by time chronologically
        tasks.sort((a, b) => a.time.localeCompare(b.time));

        weekPlan[day] = {
          day_name_da: dayNameDa,
          day_name_en: dayNameEn,
          tasks: tasks
        };
      });

      return weekPlan;
    };

    // --- 1. APPLICATION SETTINGS SCREEN INTERACTION ---
    const saveSettingsBtn = document.getElementById('btn-save-settings');
    if (saveSettingsBtn) {
      const settingsFields = [
        'settings-language', 'settings-desktop-layout', 'settings-mobile-layout',
        'settings-show-passed-days', 'settings-highlight-today', 'settings-show-dates', 
        'settings-show-week-number',
        'settings-days-shown', 'settings-widgets-include-adhoc',
        'settings-motivation-enabled', 'settings-motivation-mode', 'settings-motivation-messages'
      ];
      document.querySelectorAll('.settings-widget').forEach(el => el.addEventListener('change', markDirty));
      
      settingsFields.forEach(id => {
        const el = document.getElementById(id);
        if (el) el.addEventListener('change', markDirty);
      });

      saveSettingsBtn.addEventListener('click', async () => {
        // Gather settings values
        const language = document.getElementById('settings-language').value;
        const desktopLayout = document.getElementById('settings-desktop-layout').value;
        const mobileLayout = document.getElementById('settings-mobile-layout').value;
        const showPassedDays = document.getElementById('settings-show-passed-days').checked;
        const highlightToday = document.getElementById('settings-highlight-today').checked;
        const showDates = document.getElementById('settings-show-dates').checked;
        const showWeekNumber = document.getElementById('settings-show-week-number').checked;
        const daysShown = parseInt(document.getElementById('settings-days-shown').value, 10) || 0;

        const payload = {
          language: language,
          desktop_layout: desktopLayout,
          mobile_layout: mobileLayout,
          show_passed_days: showPassedDays,
          highlight_today: highlightToday,
          show_dates: showDates,
          show_week_number: showWeekNumber,
          days_shown: daysShown,
          completion_widgets: Array.from(document.querySelectorAll('.settings-widget:checked')).map(el => el.value),
          widgets_include_adhoc: document.getElementById('settings-widgets-include-adhoc').checked,
          motivation_enabled: document.getElementById('settings-motivation-enabled').checked,
          motivation_mode: document.getElementById('settings-motivation-mode').value,
          motivation_messages: document.getElementById('settings-motivation-messages').value.split('\n').map(m => m.trim()).filter(Boolean)
        };

        try {
          const response = await fetch('/api/save', {
            method: 'POST',
            headers: {
              'Content-Type': 'application/json',
            },
            body: JSON.stringify(payload)
          });

          if (!response.ok) {
            throw new Error('Failed to save settings');
          }

          // Successfully saved, prevent warnings
          isDirty = false;
          showToast(saveSettingsBtn.dataset.successMsg || 'Saved successfully!');

          setTimeout(() => {
            window.location.href = '/';
          }, 1000);
        } catch (err) {
          console.error(err);
          showToast('Error: ' + err.message);
        }
      });
    }

    // --- 2. TEMPLATE EDITOR SCREEN INTERACTION ---
    const saveTemplateFormBtn = document.getElementById('btn-save-template-form');
    if (saveTemplateFormBtn) {
      saveTemplateFormBtn.addEventListener('click', async () => {
        // Rows without a title aren't saved, so only their times don't matter
        let firstInvalid = null;
        document.querySelectorAll('.task-row').forEach(row => {
          if (!row.querySelector('.input-title').value.trim()) return;
          if (checkRowTime(row) === null && !firstInvalid) firstInvalid = row;
        });
        if (firstInvalid) {
          showInvalidTime(firstInvalid);
          return;
        }
        const weekPlan = gatherWeekPlan();
        try {
          const response = await fetch('/api/save-template', {
            method: 'POST',
            headers: {
              'Content-Type': 'application/json',
            },
            body: JSON.stringify(weekPlan)
          });

          if (!response.ok) {
            throw new Error('Failed to save template changes');
          }

          showToast(saveTemplateFormBtn.dataset.successMsg || 'Template saved successfully!');
          isDirty = false;
          setTimeout(() => {
            window.location.reload();
          }, 1000);
        } catch (err) {
          console.error(err);
          showToast('Error: ' + err.message);
        }
      });
    }
  }
});
