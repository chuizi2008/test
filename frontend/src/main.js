import './style.css';
import {
    BeginScreenshot,
    GetConfig,
    Login,
    Logout,
    OpenMessageFile,
    PickAndSend,
    PickSaveDir,
    SaveMessageFile,
    EndScreenshot,
    SaveSettings,
    SendScreenshot,
    SendText,
    SetChatTarget,
    SetFocused,
} from '../wailsjs/go/main/App';
import { EventsOn, OnFileDrop } from '../wailsjs/runtime/runtime';

const state = {
    me: null,
    friends: [],
    target: 0,
    messages: {},
    shot: '',
    sel: null,
};

const $ = (id) => document.getElementById(id);

function toast(msg) {
    if (!msg) return;
    const node = $('toast');
    node.textContent = msg;
    node.hidden = false;
    clearTimeout(toast.timer);
    toast.timer = setTimeout(() => { node.hidden = true; }, 2400);
}

function show(id, on) {
    const node = $(id);
    node.hidden = !on;
    node.style.display = on ? '' : 'none';
}

function threadId(msg) {
    if (!state.me) return msg.from;
    return msg.from === state.me.id ? msg.to : msg.from;
}

function friendById(id) {
    return state.friends.find((f) => f.id === id);
}

function ensureFriend(id, name) {
    let friend = friendById(id);
    if (friend) return friend;
    const letter = (name || '?').slice(0, 1);
    friend = {
        id,
        nickname: name || String(id),
        letter,
        bg: '#1145a4',
        fg: '#ffffff',
        online: true,
        group: false,
    };
    state.friends.unshift(friend);
    return friend;
}

function avatar(friend) {
    const node = document.createElement('span');
    node.className = 'avatar';
    node.style.background = friend.bg;
    node.style.color = friend.fg;
    node.textContent = friend.letter || '?';
    return node;
}

function renderFriends() {
    const root = $('friends');
    root.replaceChildren();
    if (state.friends.length === 0) {
        const empty = document.createElement('div');
        empty.className = 'empty';
        empty.textContent = '没有好友';
        root.append(empty);
        return;
    }
    for (const friend of state.friends) {
        const btn = document.createElement('button');
        btn.type = 'button';
        btn.className = 'friend' + (friend.id === state.target ? ' active' : '');
        const meta = document.createElement('span');
        meta.className = 'meta';
        const name = document.createElement('span');
        name.className = 'name';
        name.textContent = friend.nickname || String(friend.id);
        const sub = document.createElement('span');
        sub.className = 'sub';
        sub.textContent = friend.group ? '群' : (friend.online ? '在线' : '离线');
        meta.append(name, sub);
        btn.append(avatar(friend), meta);
        if (friend.unread) {
            const badge = document.createElement('span');
            badge.className = 'badge';
            badge.textContent = String(friend.unread);
            btn.append(badge);
        }
        btn.addEventListener('click', () => selectFriend(friend.id));
        root.append(btn);
    }
}

function selectFriend(id) {
    state.target = id;
    const friend = friendById(id);
    if (friend) friend.unread = 0;
    $('peer').textContent = friend ? friend.nickname : '选择一个会话';
    SetChatTarget(id).catch(() => {});
    renderFriends();
    renderLog();
}

function renderLog() {
    const root = $('log');
    root.replaceChildren();
    if (!state.target) {
        const empty = document.createElement('div');
        empty.className = 'empty';
        empty.textContent = '从左边选一个会话';
        root.append(empty);
        return;
    }
    const list = state.messages[state.target] || [];
    if (list.length === 0) {
        const empty = document.createElement('div');
        empty.className = 'empty';
        empty.textContent = '还没有消息';
        root.append(empty);
        return;
    }
    for (const msg of list) root.append(renderMessage(msg));
    root.scrollTop = root.scrollHeight;
}

function renderMessage(msg) {
    if (msg.type === 'focus') {
        const note = document.createElement('div');
        note.className = 'center-note';
        note.textContent = msg.mine ? '你戳了一下' : (msg.senderName || '对方') + '戳了你一下';
        return note;
    }
    const row = document.createElement('div');
    row.className = 'msg' + (msg.mine ? ' mine' : '');
    const who = friendById(msg.sender) || {
        letter: (msg.senderName || '?').slice(0, 1),
        bg: '#1145a4',
        fg: '#ffffff',
    };
    const bubble = document.createElement('div');
    bubble.className = 'bubble' + (msg.type === 'image' ? ' media' : '');
    if (msg.type === 'text') {
        bubble.textContent = msg.text;
    } else if (msg.type === 'image') {
        bubble.append(fileBody(msg, true));
    } else {
        bubble.append(fileBody(msg, false));
    }
    row.append(avatar(who), bubble);
    return row;
}

function fileBody(msg, image) {
    const box = document.createElement('div');
    box.className = 'file';
    if (image && msg.status === 'done' && msg.fileKey) {
        const img = document.createElement('img');
        img.alt = msg.fileName || '图片';
        img.src = fileURL(msg.fileKey);
        img.addEventListener('click', () => openFile(msg));
        box.append(img);
    } else {
        const name = document.createElement('span');
        name.className = 'name';
        name.textContent = msg.fileName || (image ? '图片' : '文件');
        box.append(name);
    }
    if (msg.status === 'uploading') {
        const bar = document.createElement('div');
        bar.className = 'progress';
        const span = document.createElement('span');
        span.style.width = Math.round((msg.progress || 0) * 100) + '%';
        bar.append(span);
        const label = document.createElement('span');
        label.textContent = '发送中';
        box.append(bar, label);
    } else if (msg.status === 'error') {
        const label = document.createElement('span');
        label.textContent = '发送失败';
        box.append(label);
    } else if (!image) {
        const row = document.createElement('div');
        row.className = 'row';
        const open = document.createElement('button');
        open.type = 'button';
        open.textContent = '打开';
        open.addEventListener('click', () => openFile(msg));
        const save = document.createElement('button');
        save.type = 'button';
        save.className = 'ghost';
        save.textContent = '另存为';
        save.addEventListener('click', () => saveFile(msg));
        row.append(open, save);
        box.append(row);
    }
    return box;
}

function fileURL(fileKey) {
    return 'http://' + $('server').value.trim() + '/downFile?file=' + encodeURIComponent(fileKey);
}

function openFile(msg) {
    OpenMessageFile(msg.fileKey, msg.fileName).catch((err) => toast(String(err)));
}

function saveFile(msg) {
    SaveMessageFile(msg.fileKey, msg.fileName).catch((err) => toast(String(err)));
}

function addMessage(msg) {
    const id = threadId(msg);
    ensureFriend(id, msg.mine ? '' : msg.senderName);
    const list = state.messages[id] || (state.messages[id] = []);
    const idx = list.findIndex((item) => item.id === msg.id);
    if (idx >= 0) {
        list[idx] = { ...list[idx], ...msg };
    } else {
        list.push(msg);
    }
    const friend = friendById(id);
    if (idx < 0 && friend && id !== state.target && !msg.mine) {
        friend.unread = (friend.unread || 0) + 1;
        state.friends = [friend, ...state.friends.filter((item) => item.id !== id)];
    }
    renderFriends();
    if (id === state.target) renderLog();
}

function patchMessage(id, patch) {
    for (const list of Object.values(state.messages)) {
        const msg = list.find((item) => item.id === id);
        if (!msg) continue;
        Object.assign(msg, patch);
        if (threadId(msg) === state.target) renderLog();
        return;
    }
}

function enterChat(view) {
    state.me = view.me;
    state.friends = view.friends || [];
    if (!view.reconnect) {
        state.messages = {};
        state.target = 0;
        $('peer').textContent = '选择一个会话';
    }
    $('me-name').textContent = view.me.nickname || '我';
    show('login', false);
    show('settings', false);
    show('chat', true);
    renderFriends();
    renderLog();
}

function enterLogin() {
    state.me = null;
    state.friends = [];
    state.target = 0;
    state.messages = {};
    SetChatTarget(0).catch(() => {});
    closeShot();
    show('chat', false);
    show('login', true);
}

async function withButton(button, fn) {
    button.disabled = true;
    try {
        await fn();
    } catch (err) {
        toast(String(err));
    } finally {
        button.disabled = false;
    }
}

$('login-form').addEventListener('submit', (event) => {
    event.preventDefault();
    withButton($('login-btn'), () => Login($('server').value, $('nick').value, $('pass').value));
});

$('open-settings').addEventListener('click', () => show('settings', true));
$('close-settings').addEventListener('click', () => show('settings', false));
$('settings-form').addEventListener('submit', (event) => {
    event.preventDefault();
    const button = $('save-settings');
    withButton(button, async () => {
        await SaveSettings($('server').value, $('savedir').value, $('sortsender').checked);
        show('settings', false);
        toast('已保存');
    });
});

$('pick-dir').addEventListener('click', () => {
    PickSaveDir().then(async (dir) => {
        if (dir) $('savedir').value = dir;
        await SaveSettings($('server').value, $('savedir').value, $('sortsender').checked);
    }).catch((err) => toast(String(err)));
});
$('pick-dir-chat').addEventListener('click', () => {
    PickSaveDir().then((dir) => { if (dir) $('savedir').value = dir; }).catch((err) => toast(String(err)));
});

$('logout').addEventListener('click', () => Logout().catch((err) => toast(String(err))));

$('send').addEventListener('click', sendBox);
$('box').addEventListener('keydown', (event) => {
    if (event.key === 'Enter' && !event.shiftKey) {
        event.preventDefault();
        sendBox();
    }
});

function sendBox() {
    const text = $('box').value;
    if (!state.target) {
        toast('先选择一个会话');
        return;
    }
    if (!text.trim()) return;
    const target = state.target;
    $('box').value = '';
    SendText(target, text).catch((err) => {
        $('box').value = text;
        toast(String(err));
    });
}

$('file-btn').addEventListener('click', () => {
    if (!state.target) return toast('先选择一个会话');
    PickAndSend(state.target, false).catch((err) => toast(String(err)));
});
$('image-btn').addEventListener('click', () => {
    if (!state.target) return toast('先选择一个会话');
    PickAndSend(state.target, true).catch((err) => toast(String(err)));
});

$('shot-btn').addEventListener('click', () => {
    if (!state.target) return toast('先选择一个会话');
    withButton($('shot-btn'), async () => {
        const url = await BeginScreenshot();
        openShot(url);
    });
});

function openShot(url) {
    state.sel = null;
    const stage = $('shot-stage');
    stage.replaceChildren();
    const frame = document.createElement('div');
    frame.id = 'shot-frame';
    const img = document.createElement('img');
    img.id = 'shot-img';
    img.alt = '截图';
    const sel = document.createElement('div');
    sel.id = 'sel';
    frame.append(img, sel);
    stage.append(frame);
    img.addEventListener('load', () => fitShot(img));
    img.addEventListener('error', () => toast('截图没有显示出来'));
    show('shot', true);
    img.src = url;
    bindSelection(frame, sel);
    placeTools();
}

function fitShot(img) {
    const stage = $('shot-stage');
    const scale = Math.min(stage.clientWidth / img.naturalWidth, stage.clientHeight / img.naturalHeight);
    img.style.width = Math.max(1, Math.floor(img.naturalWidth * scale)) + 'px';
    img.style.height = Math.max(1, Math.floor(img.naturalHeight * scale)) + 'px';
    state.sel = null;
    const sel = $('sel');
    if (sel) sel.style.display = 'none';
    placeTools();
}

function bindSelection(frame, sel) {
    let start = null;
    frame.addEventListener('pointerdown', (event) => {
        if (event.button !== 0) return;
        const rect = frame.getBoundingClientRect();
        start = { x: event.clientX - rect.left, y: event.clientY - rect.top };
        frame.setPointerCapture(event.pointerId);
    });
    frame.addEventListener('pointermove', (event) => {
        if (!start) return;
        paintSel(frame, sel, start, event);
    });
    frame.addEventListener('pointerup', (event) => {
        if (!start) return;
        paintSel(frame, sel, start, event);
        start = null;
        placeTools();
    });
    frame.addEventListener('dblclick', (event) => {
        event.preventDefault();
        shipShot(0, 0, 0, 0);
    });
}

function paintSel(frame, sel, start, event) {
    const rect = frame.getBoundingClientRect();
    const x = clamp(event.clientX - rect.left, 0, rect.width);
    const y = clamp(event.clientY - rect.top, 0, rect.height);
    const left = Math.min(start.x, x);
    const top = Math.min(start.y, y);
    const width = Math.abs(x - start.x);
    const height = Math.abs(y - start.y);
    sel.style.display = width < 2 && height < 2 ? 'none' : 'block';
    sel.style.left = left + 'px';
    sel.style.top = top + 'px';
    sel.style.width = width + 'px';
    sel.style.height = height + 'px';
    state.sel = { left, top, width, height };
    const natural = cropRect();
    $('shot-size').textContent = natural ? natural.w + ' × ' + natural.h : '';
}

function clamp(n, min, max) {
    return Math.max(min, Math.min(max, n));
}

function placeTools() {
    const tools = $('shot-tools');
    const frame = $('shot-frame');
    const sel = state.sel;
    if (!tools || !frame) return;
    const rect = frame.getBoundingClientRect();
    let left = rect.left + 12;
    let top = rect.top + 12;
    if (sel && sel.width >= 4 && sel.height >= 4) {
        left = rect.left + sel.left + sel.width - tools.offsetWidth;
        top = rect.top + sel.top + sel.height + 8;
        if (left < 8) left = 8;
        if (top + tools.offsetHeight > window.innerHeight - 8) {
            top = rect.top + sel.top - tools.offsetHeight - 8;
        }
    }
    tools.style.left = left + 'px';
    tools.style.top = top + 'px';
}

function cropRect() {
    const img = $('shot-img');
    const sel = state.sel;
    if (!img || !sel || sel.width < 4 || sel.height < 4 || !img.clientWidth || !img.clientHeight) {
        return null;
    }
    const scaleX = img.naturalWidth / img.clientWidth;
    const scaleY = img.naturalHeight / img.clientHeight;
    return {
        x: Math.round(sel.left * scaleX),
        y: Math.round(sel.top * scaleY),
        w: Math.max(1, Math.round(sel.width * scaleX)),
        h: Math.max(1, Math.round(sel.height * scaleY)),
    };
}

function sendCurrentShot() {
    const rect = cropRect();
    if (!rect) {
        shipShot(0, 0, 0, 0);
        return;
    }
    shipShot(rect.x, rect.y, rect.w, rect.h);
}

$('shot-tools').addEventListener('pointerdown', (event) => event.stopPropagation());
$('shot-cancel').addEventListener('click', () => closeShot());
$('shot-send').addEventListener('click', () => sendCurrentShot());

window.addEventListener('keydown', (event) => {
    if ($('shot').hidden) return;
    if (event.key === 'Escape') {
        event.preventDefault();
        closeShot();
    } else if (event.key === 'Enter') {
        event.preventDefault();
        sendCurrentShot();
    }
});

window.addEventListener('resize', () => {
    const img = $('shot-img');
    if (img && !$('shot').hidden) fitShot(img);
});

function closeShot() {
    state.sel = null;
    show('shot', false);
    EndScreenshot().catch(() => {});
}

function shipShot(x, y, w, h) {
    const target = state.target;
    closeShot();
    SendScreenshot(target, x, y, w, h).catch((err) => toast(String(err)));
}

// Windows only resolves dropped file paths after the page registers this listener.
OnFileDrop(() => {}, false);

window.addEventListener('blur', () => SetFocused(false).catch(() => {}));
window.addEventListener('focus', () => SetFocused(true).catch(() => {}));

EventsOn('login', (view) => enterChat(view));
EventsOn('logout', (msg) => {
    enterLogin();
    toast(msg);
});
EventsOn('message', (msg) => addMessage(msg));
EventsOn('progress', (view) => patchMessage(view.id, { progress: view.value, status: 'uploading' }));
EventsOn('msgstatus', (view) => patchMessage(view.id, { status: view.status, progress: view.status === 'done' ? 1 : 0 }));
EventsOn('online', (friend) => {
    const prev = friendById(friend.id);
    friend.unread = prev ? prev.unread : 0;
    state.friends = [friend, ...state.friends.filter((item) => item.id !== friend.id)];
    renderFriends();
});
EventsOn('offline', (id) => {
    const friend = friendById(id);
    if (!friend) return;
    friend.online = false;
    friend.bg = '#9aa0a6';
    friend.fg = '#f4f6f8';
    renderFriends();
});
EventsOn('status', (friend) => {
    const prev = friendById(friend.id);
    if (!prev) {
        state.friends.push(friend);
    } else {
        friend.unread = prev.unread || 0;
        Object.assign(prev, friend);
    }
    if (state.me && friend.id === state.me.id) {
        state.me = friend;
        $('me-name').textContent = friend.nickname || '我';
    }
    renderFriends();
    renderLog();
});
EventsOn('toast', (msg) => toast(msg));
EventsOn('conn', (status) => {
    const node = $('conn');
    if (status === 'online') {
        node.textContent = '在线';
        node.classList.remove('warn');
    } else {
        node.textContent = '重连中';
        node.classList.add('warn');
    }
});

GetConfig().then((cfg) => {
    $('server').value = cfg.server || '127.0.0.1:7457';
    $('nick').value = cfg.nickname || '';
    $('pass').value = cfg.password || '';
    $('savedir').value = cfg.saveDir || '';
    $('sortsender').checked = !!cfg.sortBySender;
}).catch((err) => toast(String(err)));
