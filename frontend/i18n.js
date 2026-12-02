// HandDrop's phone pages are written in English. This file is the single
// Portuguese catalogue: the English source text is the key, so a page never
// carries a second copy of its copy and a missing string is obvious rather
// than silently half-translated.
//
// The language is chosen from localStorage, then the hd_lang cookie (set from
// Accept-Language by the server), then the browser, and English is the
// fallback. Switching reloads the page: every page builds its strings from
// this catalogue on load, so a reload is the honest way to re-render.
(() => {
  'use strict';

  const PT = {
    // Shared chrome
    'HandDrop needs JavaScript enabled to send files.': 'O HandDrop precisa de JavaScript para enviar ficheiros.',
    'HandDrop needs JavaScript enabled to open this transfer.': 'O HandDrop precisa de JavaScript para abrir esta transferência.',
    'Local network only · nothing leaves your Wi-Fi': 'Só na rede local · nada sai do teu Wi-Fi',
    'the PC': 'o PC',
    'your PC': 'o teu PC',
    'This phone': 'Este telemóvel',
    'Phone': 'Telemóvel',

    // Receive (/r)
    'Send to': 'Enviar para',
    'Send files': 'Enviar ficheiros',
    'Photos, videos, documents or any other file — pick what you need.': 'Fotos, vídeos, documentos ou qualquer outro ficheiro — escolhe o que precisas.',
    'Choose files': 'Escolher ficheiros',
    'Choose a folder': 'Escolher uma pasta',
    'Take a photo': 'Tirar uma foto',
    'Send text or a link': 'Enviar texto ou um link',
    'HandDrop — Save files': 'HandDrop — Guardar ficheiros',
    'HandDrop — Send to your PC': 'HandDrop — Enviar para o teu PC',
    'HandDrop — Send to the PC': 'HandDrop — Enviar para o PC',
    'Send to the PC': 'Enviar para o PC',
    '1 file': '1 ficheiro',
    'This transfer': 'Esta transferência',
    'This PC': 'Este PC',
    'Received files': 'Ficheiros recebidos',
    'Everything HandDrop received, read from disk — it is still here after a restart.': 'Tudo o que o HandDrop recebeu, lido do disco — continua aqui depois de reiniciar.',
    'Refresh': 'Atualizar',
    'Nothing yet. Files a phone sends appear here with time, size and source.': 'Ainda nada. Os ficheiros que um telemóvel envia aparecem aqui com hora, tamanho e origem.',
    'Back to HandDrop': 'Voltar ao HandDrop',
    'HandDrop — History': 'HandDrop — Histórico',
    'Missing from disk': 'Já não está no disco',
    'Show in folder': 'Mostrar na pasta',
    'Copy path': 'Copiar caminho',
    'Copied': 'Copiado',
    'Could not copy the path.': 'Não foi possível copiar o caminho.',
    'Could not open it. The file may have moved.': 'Não foi possível abrir. O ficheiro pode ter mudado de sítio.',
    'Could not read the history.': 'Não foi possível ler o histórico.',
    'Download all as one ZIP': 'Transferir tudo num ZIP',
    'On the PC, choose the files again to create a new code.': 'No PC, escolhe os ficheiros novamente para criar um código novo.',
    'Tap a file to bring it back on screen. A photo can be saved by pressing and holding it; a PDF or a video opens with Open, and Save puts any file in Files or Downloads.': 'Toca num ficheiro para o trazer de volta ao ecrã. Uma foto guarda-se mantendo o dedo; um PDF ou um vídeo abre com Abrir, e Guardar põe qualquer ficheiro em Files ou Transferências.',
    'Paste a link or type a note for the PC': 'Cola um link ou escreve uma nota para o PC',
    'Send text': 'Enviar texto',
    'Up to 2 GB per send · 1,000 files': 'Até 2 GB por envio · 1.000 ficheiros',
    'Sent over your Wi-Fi. Nothing goes to the cloud.': 'Enviado pelo teu Wi-Fi. Nada vai para a nuvem.',
    'Ready to send': 'Pronto para enviar',
    'Sending starts in a moment — tap Send now to go immediately.': 'O envio começa dentro de momentos — toca em Enviar para avançar já.',
    'The PC is waiting. Sending starts in a moment.': 'O PC está à espera. O envio começa dentro de momentos.',
    'Send to PC': 'Enviar para o PC',
    'Choose different files': 'Escolher outros ficheiros',
    'Sending…': 'A enviar…',
    'Keep this page open for a moment.': 'Mantém esta página aberta por um momento.',
    'Keep this page open until the send finishes.': 'Mantém esta página aberta até o envio terminar.',
    'Sent to your PC': 'Enviado para o teu PC',
    'On the PC, choose where to save it.': 'No PC, escolhe onde guardar.',
    'You can close this page.': 'Podes fechar esta página.',
    'You can close this page. This code cannot be reused.': 'Podes fechar esta página. Este código não pode ser reutilizado.',
    'This phone is linked': 'Este telemóvel está ligado',
    'Next time, open HandDrop from your home screen. No code to scan. Linking only saves that step — your file is still waiting for Save on the PC.': 'Da próxima vez, abre o HandDrop a partir do ecrã inicial. Não há código para ler. Ligar só poupa esse passo — o teu ficheiro continua à espera de Guardar no PC.',
    'Open HandDrop': 'Abrir o HandDrop',
    'In your browser menu, choose': 'No menu do browser, escolhe',
    'Add to Home Screen': 'Adicionar ao ecrã inicial',
    'Security mode': 'Modo de segurança',
    'Enter the Access PIN': 'Introduzir o PIN de acesso',
    'Enter the PIN set in Settings → Security on the PC. It is never shown here.': 'Introduz o PIN definido em Definições → Segurança no PC. Nunca é mostrado aqui.',
    'Enter the PIN set in Settings → Security on the PC. It is never shown on this screen.': 'Introduz o PIN definido em Definições → Segurança no PC. Nunca é mostrado neste ecrã.',
    'Unlock': 'Desbloquear',
    'Five attempts on this phone.': 'Cinco tentativas neste telemóvel.',
    'This code expired': 'Este código expirou',
    'On the PC, create a new code in the Receive tab.': 'No PC, cria um novo código no separador Receber.',
    'Nothing was sent.': 'Nada foi enviado.',
    'The PC is not responding': 'O PC não está a responder',
    'Check that HandDrop is open on the PC and that this phone is on the same Wi-Fi.': 'Confirma que o HandDrop está aberto no PC e que este telemóvel está no mesmo Wi-Fi.',
    'This code was already used': 'Este código já foi usado',
    'Nothing new was sent.': 'Nada de novo foi enviado.',
    'This code is no longer valid': 'Este código já não é válido',
    'Try again.': 'Tenta novamente.',
    'The files are still selected.': 'Os ficheiros continuam selecionados.',
    'Transfers paused on the PC.': 'Transferências em pausa no PC.',
    'The files are still selected. Resume transfers in HandDrop Settings, then tap Send.': 'Os ficheiros continuam selecionados. Retoma as transferências nas Definições do HandDrop e toca em Enviar.',
    'The PC is out of disk space. Free some space and try again.': 'O PC está sem espaço em disco. Liberta espaço e tenta novamente.',
    'The PC could not save the files. Try again.': 'O PC não conseguiu guardar os ficheiros. Tenta novamente.',
    'Could not reach the PC. Check that both devices are on the same Wi-Fi.': 'Não foi possível contactar o PC. Confirma que os dois dispositivos estão no mesmo Wi-Fi.',
    'Could not reach the PC. Check the Wi-Fi.': 'Não foi possível contactar o PC. Confirma o Wi-Fi.',
    'The upload was canceled. Try again.': 'O envio foi cancelado. Tenta novamente.',
    'That batch is too large. Try fewer or smaller files.': 'Esse lote é demasiado grande. Tenta com menos ficheiros ou mais pequenos.',
    'The PC did not respond. Check the Wi-Fi and try again.': 'O PC não respondeu. Confirma o Wi-Fi e tenta novamente.',
    'The PIN has six digits.': 'O PIN tem seis dígitos.',
    'Wrong PIN.': 'PIN errado.',
    'Wrong PIN. Check Settings → Security on the PC.': 'PIN errado. Confirma em Definições → Segurança no PC.',
    'Opening the picker…': 'A abrir o seletor…',
    'Cancel': 'Cancelar',

    // Phone (/phone)
    'Opening HandDrop…': 'A abrir o HandDrop…',
    'Not linked yet': 'Ainda não está ligado',
    'Link this phone to your PC': 'Ligar este telemóvel ao teu PC',
    'On the PC, open the Receive tab and show a QR code. Scan it once with this phone. After that, no code is needed.': 'No PC, abre o separador Receber e mostra um código QR. Lê-o uma vez com este telemóvel. Depois disso, não é preciso código.',
    'Check again': 'Verificar novamente',
    'This phone and the PC need to be on the same': 'Este telemóvel e o PC têm de estar no mesmo',
    '. Nothing leaves your network.': '. Nada sai da tua rede.',
    'Linked': 'Ligado',
    'Send files to your PC': 'Enviar ficheiros para o teu PC',
    'No new QR needed. Choose photos, videos, documents or any file.': 'Não é preciso um novo QR. Escolhe fotos, vídeos, documentos ou qualquer ficheiro.',
    'This phone stays linked for': 'Este telemóvel fica ligado durante',
    'days. Add this page to your home screen for one-tap sending.': 'dias. Adiciona esta página ao ecrã inicial para enviares com um toque.',
    'Saved on the PC.': 'Guardado no PC.',
    'Send more': 'Enviar mais',
    'Unlink this phone': 'Desligar este telemóvel',
    'Tap again to unlink': 'Toca outra vez para desligar',
    'Unlinking…': 'A desligar…',
    'Could not unlink. Try again': 'Não foi possível desligar. Tenta novamente',
    'This phone is unlinked': 'Este telemóvel foi desligado',
    'Scan a receive code on the PC to link it again.': 'Lê um código de receção no PC para o ligar novamente.',
    'This phone is no longer linked': 'Este telemóvel já não está ligado',
    'On the PC, create a receive code, then scan it with this phone again.': 'No PC, cria um código de receção e lê-o novamente com este telemóvel.',
    'Enter the Access PIN to unlock this phone.': 'Introduz o PIN de acesso para desbloquear este telemóvel.',
    'Already saved': 'Já guardado',
    'That file is already on the PC.': 'Esse ficheiro já está no PC.',
    'Those files are already on the PC.': 'Esses ficheiros já estão no PC.',
    'The PC did not save those files. Try again.': 'O PC não guardou esses ficheiros. Tenta novamente.',

    // Drop (PC → phone)
    'Save files': 'Guardar ficheiros',
    'From': 'De',
    'Files the PC sends to this phone appear here, ready to save.': 'Os ficheiros que o PC envia para este telemóvel aparecem aqui, prontos a guardar.',
    'Open': 'Abrir',
    'Open on this phone': 'Abrir neste telemóvel',
    'Copy text': 'Copiar texto',
    'Save': 'Guardar',
    'Discard this file': 'Descartar este ficheiro',
    'Save all at once…': 'Guardar tudo de uma vez…',
    'Keep the original HEIC': 'Manter o HEIC original',
    'See all files': 'Ver todos os ficheiros',
    'Save them one at a time instead': 'Guardar um a um em vez disso',
    'Finish': 'Terminar',
    'Finish ends the hand-off on the PC. The files you saved stay on your phone.': 'Terminar encerra a transferência no PC. Os ficheiros que guardaste ficam no teu telemóvel.',
    'Save the files on your phone': 'Guardar os ficheiros no teu telemóvel',
    'Download again': 'Transferir novamente',
    'Ready to save': 'Pronto para guardar',
    'One moment.': 'Um momento.',
    'Nothing left to save': 'Não há nada para guardar',
    'You discarded every file in this transfer.': 'Descartaste todos os ficheiros desta transferência.',
    'Tap Finish and this tab closes. The code on your PC stops waiting.': 'Toca em Terminar e este separador fecha. O código no PC deixa de esperar.',
    'Press and hold the photo to save it to your gallery.': 'Mantém o dedo na foto para a guardar na galeria.',
    'Press and hold a photo to save it to your gallery; other files download.': 'Mantém o dedo numa foto para a guardar na galeria; os outros ficheiros são transferidos.',
    'Press and hold the photo, then choose “Save to Photos”.': 'Mantém o dedo na foto e escolhe “Guardar em Fotos”.',
    'This browser cannot show this photo. The button below still downloads the full file.': 'Este browser não consegue mostrar esta foto. O botão abaixo transfere na mesma o ficheiro completo.',
    'This browser cannot share the batch at once. Use the ZIP instead.': 'Este browser não consegue partilhar o lote de uma vez. Usa o ZIP.',
    'The share sheet could not take the batch. Use the ZIP instead.': 'A folha de partilha não aceitou o lote. Usa o ZIP.',
    'Share cancelled. Nothing was lost.': 'Partilha cancelada. Nada se perdeu.',
    'Handed to the share sheet. Choose Files, Photos or another app there.': 'Entregue à folha de partilha. Escolhe Files, Fotos ou outra app.',
    'Text copied — paste it wherever you need.': 'Texto copiado — cola onde precisares.',
    'Could not copy the text. Open it instead.': 'Não foi possível copiar o texto. Abre-o em vez disso.',
    'Could not prepare the download. Nothing was saved. Check the Wi-Fi and try again.': 'Não foi possível preparar a transferência. Nada foi guardado. Confirma o Wi-Fi e tenta novamente.',
    'Nothing was saved on this phone.': 'Nada foi guardado neste telemóvel.',
    'The PC could not discard this photo. Try again.': 'O PC não conseguiu descartar esta foto. Tenta novamente.',
    'Preparing…': 'A preparar…',
    'Preparing the batch for your share sheet…': 'A preparar o lote para a folha de partilha…',
    'Close': 'Fechar',
    'Done': 'Concluído',
    'Not now': 'Agora não',
    'Next': 'Seguinte',
    'Previous': 'Anterior',

    // Mobile (legacy /)
    'Drop': 'Largar',
    'Receive': 'Receber',
    'Send': 'Enviar',
    'Link': 'Ligar',
    'Invite a phone': 'Convidar um telemóvel',
    'Invite another phone': 'Convidar outro telemóvel',
    'Name this phone': 'Dar nome a este telemóvel',
    'Phone name': 'Nome do telemóvel',
    'Save name': 'Nome ao guardar',
    'The PC sees this name when you send files.': 'O PC vê este nome quando envias ficheiros.',
    'Local transfer': 'Transferência local',
    'Nothing from the PC yet': 'Ainda nada do PC',
    'Connecting': 'A ligar',
    'Checking this link…': 'A verificar esta ligação…',
    'Copy link': 'Copiar link',
    'Skip the address next time': 'Saltar o endereço da próxima vez',
    'Add HandDrop to your home screen.': 'Adiciona o HandDrop ao ecrã inicial.',
    'Close HandDrop?': 'Fechar o HandDrop?',
    'Closes this page and takes you back to your browser.': 'Fecha esta página e volta ao teu browser.',
    'Closing HandDrop on this phone will return you to the default browser.': 'Fechar o HandDrop neste telemóvel devolve-te ao browser predefinido.',
    'Closing…': 'A fechar…',
    'Confirm': 'Confirmar',
    'Take a photo or choose any file. Sending starts right away.': 'Tira uma foto ou escolhe qualquer ficheiro. O envio começa logo.',
    'Save it on this phone.': 'Guarda-o neste telemóvel.',
    'Saved.': 'Guardado.',
    'Sent to the PC': 'Enviado para o PC',
    'The PC is waiting.': 'O PC está à espera.',
    'Open the link on the other phone. The Access PIN is set in Settings → Security on the PC and is never shown here.': 'Abre o link no outro telemóvel. O PIN de acesso é definido em Definições → Segurança no PC e nunca é mostrado aqui.',
    'Access PIN': 'PIN de acesso',
  };

  // Strings that carry a count or a name cannot be a fixed key. These rules
  // run after the exact lookup and cover the sentence shapes the pages build.
  const RULES = [
    [/^(\d+) files? sent$/, (m) => `${m[1]} ficheiro${m[1] === '1' ? '' : 's'} enviado${m[1] === '1' ? '' : 's'}`],
    [/^(\d+) files? saved on the PC\.$/, (m) => `${m[1]} ficheiro${m[1] === '1' ? '' : 's'} guardado${m[1] === '1' ? '' : 's'} no PC.`],
    [/^Saved on the PC\. (\d+) did not go through\.$/, (m) => `Guardado no PC. ${m[1]} não passaram.`],
    [/^On the PC, choose where to save these (\d+) files\.$/, (m) => `No PC, escolhe onde guardar estes ${m[1]} ficheiros.`],
    [/^(\d+) files? reached the PC\. The rest of the batch was too large\.$/, (m) => `${m[1]} ficheiro${m[1] === '1' ? '' : 's'} chegou${m[1] === '1' ? 'u' : 'aram'} ao PC. O resto do lote era demasiado grande.`],
    [/^(\d+) files? reached the PC, but the transfer was interrupted\. Try again for the rest\.$/, (m) => `${m[1]} ficheiro${m[1] === '1' ? '' : 's'} chegou${m[1] === '1' ? 'u' : 'aram'} ao PC, mas a transferência foi interrompida. Tenta novamente para o resto.`],
    [/^(\d+) files? reached the PC, but the rest were too large\. Try fewer at a time\.$/, (m) => `${m[1]} ficheiro${m[1] === '1' ? '' : 's'} chegou${m[1] === '1' ? 'u' : 'aram'} ao PC, mas o resto era demasiado grande. Tenta com menos de cada vez.`],
    [/^One file reached the PC, but the transfer was interrupted\. Try again for the rest\.$/, () => 'Um ficheiro chegou ao PC, mas a transferência foi interrompida. Tenta novamente para o resto.'],
    [/^(\d+) of (\d+)$/, (m) => `${m[1]} de ${m[2]}`],
    [/^\+(\d+) more in this transfer$/, (m) => `+${m[1]} nesta transferência`],
    [/^Download all (\d+) as one ZIP$/, (m) => `Transferir os ${m[1]} num ZIP`],
    [/^Save all (\d+) at once…$/, (m) => `Guardar os ${m[1]} de uma vez…`],
    [/^See all (\d+) (files|photos|videos|documents|archives)$/, (m) => `Ver os ${m[1]} ${({ files: 'ficheiros', photos: 'fotos', videos: 'vídeos', documents: 'documentos', archives: 'arquivos' })[m[2]]}`],
    [/^Send (\d+) (files|photos|videos|documents|archives)$/, (m) => `Enviar ${m[1]} ${({ files: 'ficheiros', photos: 'fotos', videos: 'vídeos', documents: 'documentos', archives: 'arquivos' })[m[2]]}`],
    [/^(\d+) (photo|video|audio|document|archive|file)$/, (m) => `${m[1]} ${({ photo: m[1] === '1' ? 'foto' : 'fotos', video: m[1] === '1' ? 'vídeo' : 'vídeos', audio: 'áudio', document: m[1] === '1' ? 'documento' : 'documentos', archive: m[1] === '1' ? 'arquivo' : 'arquivos', file: m[1] === '1' ? 'ficheiro' : 'ficheiros' })[m[2]]}`],
    [/^Sending in (\d+)… tap Send now, or choose different files to stop\.$/, (m) => `A enviar em ${m[1]}… toca em Enviar ou escolhe outros ficheiros para parar.`],
    [/^Switch to (dark|light) theme$/, (m) => m[1] === 'dark' ? 'Mudar para o tema escuro' : 'Mudar para o tema claro'],
    [/^(\d+) of 5 attempts left on this phone\.$/, (m) => `${m[1]} de 5 tentativas restantes neste telemóvel.`],
    [/^Wrong PIN\. (\d+) (try|tries) left\.$/, (m) => `PIN errado. ${m[1]} tentativa${m[1] === '1' ? '' : 's'} restante${m[1] === '1' ? '' : 's'}.`],
    [/^Up to (.+) per send · ([\d.,]+) files$/, (m) => `Até ${m[1]} por envio · ${m[2]} ficheiros`],
    [/^That selection is (.+)\. One send carries up to (.+); choose fewer files\.$/, (m) => `Essa seleção tem ${m[1]}. Um envio leva até ${m[2]}; escolhe menos ficheiros.`],
    [/^(\d+) did not go through\.$/, (m) => `${m[1]} não passaram.`],
    [/^(\d+) files?$/, (m) => `${m[1]} ficheiro${m[1] === '1' ? '' : 's'}`],
    [/^Sending (\d+) of (\d+)…$/, (m) => `A enviar ${m[1]} de ${m[2]}…`],
    [/^A ZIP file with (\d+) (.+) downloads to your Downloads folder\. Open it in Files to (.+)\.$/, (m) => `Um ficheiro ZIP com ${m[1]} ${m[2]} é transferido para a pasta Transferências. Abre-o em Files para ${m[3]}.`],
  ];

  const COOKIE = 'hd_lang';
  const KEY = 'handdrop.lang';
  const stored = (() => {
    try { return localStorage.getItem(KEY); } catch { return ''; }
  })();
  const cookie = document.cookie.match(/(?:^|; )hd_lang=(en|pt)/);
  const browser = (navigator.language || 'en').toLowerCase().startsWith('pt') ? 'pt' : 'en';
  const lang = stored === 'pt' || stored === 'en' ? stored : (cookie ? cookie[1] : browser);

  const translate = (value) => {
    if (lang !== 'pt' || typeof value !== 'string') return value;
    const key = value.trim();
    if (!key) return value;
    if (Object.prototype.hasOwnProperty.call(PT, key)) {
      return value.replace(key, PT[key]);
    }
    for (const [pattern, build] of RULES) {
      const match = key.match(pattern);
      if (match) {
        const out = build(match);
        return value.replace(key, out);
      }
    }
    return value;
  };

  const ATTRS = ['placeholder', 'aria-label', 'title', 'alt', 'value'];
  const SKIP = /^(HandDrop|Hand|Drop|PDF|HEIC|iPhone|Android|ZIP|Wi-Fi|QR|\d.*)$/;

  const checkMode = () => new URLSearchParams(location.search).has('i18n');

  const translateAttrs = (node) => {
    if (!node || node.nodeType !== 1) return;
    for (const attr of ATTRS) {
      if (node.hasAttribute && node.hasAttribute(attr)) {
        const out = translate(node.getAttribute(attr));
        if (out !== node.getAttribute(attr)) node.setAttribute(attr, out);
      }
    }
  };

  const translateNode = (node, mark) => {
    if (node.nodeType === 3) {
      const out = translate(node.nodeValue);
      if (out !== node.nodeValue) node.nodeValue = out;
      else if (mark && lang === 'pt' && /\p{L}{3,}/u.test(node.nodeValue.trim()) && !SKIP.test(node.nodeValue.trim())) {
        node.parentElement?.setAttribute('data-i18n-missing', '1');
      }
      return;
    }
    if (node.nodeType !== 1) return;
    translateAttrs(node);
    for (const child of node.childNodes) translateNode(child, mark);
  };

  const apply = (mark) => translateNode(document.body, mark);

  // Pages build their text after load (counts, names, errors). Watch the DOM
  // so those strings pass through the same catalogue instead of every script
  // needing its own copy of the translation.
  const observer = new MutationObserver((records) => {
    for (const record of records) {
      if (record.type === 'characterData') translateNode(record.target, checkMode());
      if (record.type === 'attributes') translateAttrs(record.target);
      for (const node of record.addedNodes) translateNode(node, checkMode());
    }
  });

  const toggle = () => {
    const next = lang === 'pt' ? 'en' : 'pt';
    try { localStorage.setItem(KEY, next); } catch { /* private mode */ }
    document.cookie = `${COOKIE}=${next}; path=/; max-age=31536000; samesite=lax`;
    location.reload();
  };

  const mount = () => {
    document.documentElement.lang = lang === 'pt' ? 'pt-PT' : 'en';
    document.title = translate(document.title);
    apply(checkMode());
    observer.observe(document.body, {
      childList: true, subtree: true, characterData: true,
      attributes: true, attributeFilter: ATTRS,
    });

    const brand = document.querySelector('.brand');
    if (brand && !brand.querySelector('.langToggle')) {
      const button = document.createElement('button');
      button.type = 'button';
      button.className = 'langToggle';
      button.textContent = lang === 'pt' ? 'EN' : 'PT';
      button.title = lang === 'pt' ? 'Switch to English' : 'Mudar para português';
      button.setAttribute('aria-label', button.title);
      button.addEventListener('click', toggle);
      brand.append(button);
    }
  };

  if (document.readyState === 'loading') {
    document.addEventListener('DOMContentLoaded', mount);
  } else {
    mount();
  }

  window.HandDropI18n = { lang, t: translate, apply, toggle, PT, RULES };
})();
