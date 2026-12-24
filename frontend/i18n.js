// HandDrop's pages are written in English. This file is the engine and the
// Portuguese catalogue; frontend/i18n.langs.js carries every other language,
// generated once at build time. The English source text is the key, so a page
// never carries a second copy of its copy and a missing string is obvious
// rather than silently half-translated.
//
// The language is chosen from localStorage, then the hd_lang cookie (the PC's
// choice, or Accept-Language before the person picks one), then the browser.
// Switching repaints the page in place: every node keeps the English source it
// was born with, so no reload and no state is lost.
(() => {
  'use strict';

  const PT = {
    // Shared chrome
    'HandDrop needs JavaScript enabled to send files.': 'O HandDrop precisa de JavaScript para enviar ficheiros.',
    'HandDrop needs JavaScript enabled to open this transfer.': 'O HandDrop precisa de JavaScript para abrir esta transferência.',
    'Local network only · nothing leaves your Wi-Fi': 'Só na rede local · nada sai do teu Wi-Fi',
    'Secure connection': 'Ligação segura',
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
    'Arrives as a .txt file': 'Chega como um ficheiro .txt',
    'Text or link': 'Texto ou link',
    'Links are sent as text. HandDrop does not open them.': 'Os links são enviados como texto. O HandDrop não os abre.',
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
    'Export JSON': 'Exportar JSON',
    'Clear history': 'Limpar histórico',
    'Clear the whole history?': 'Limpar todo o histórico?',
    'Files on disk stay where they are.': 'Os ficheiros no disco ficam onde estão.',
    'Remove': 'Remover',
    'Removed from history.': 'Removido do histórico.',
    'History cleared.': 'Histórico limpo.',
    'Exported as JSON.': 'Exportado como JSON.',
    'Could not remove the entry.': 'Não foi possível remover a entrada.',
    'Could not clear the history.': 'Não foi possível limpar o histórico.',
    'Download all as one ZIP': 'Transferir tudo num ZIP',
    'On the PC, choose the files again to create a new code.': 'No PC, escolhe os ficheiros novamente para criar um código novo.',
    'Tap a file to bring it back on screen. A photo can be saved by pressing and holding it; a PDF or a video opens with Open, and Save puts any file in Files or Downloads.': 'Toca num ficheiro para o trazer de volta ao ecrã. Uma foto guarda-se mantendo o dedo; um PDF ou um vídeo abre com Abrir, e Guardar põe qualquer ficheiro em Files ou Transferências.',
    'Paste a link or type a note for the PC': 'Cola um link ou escreve uma nota para o PC',
    'Paste': 'Colar',
    'History': 'Histórico',
    'Filter by name or source': 'Filtrar por nome ou origem',
    'No matches.': 'Sem resultados.',
    'Open folder': 'Abrir pasta',
    'Send files to this PC': 'Enviar ficheiros para este PC',
    '— what this PC received.': '— o que este PC recebeu.',
    'Send text': 'Enviar texto',
    'Up to 32 GB per send · 1,000 files': 'Até 32 GB por envio · 1.000 ficheiros',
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
    [/^(\d+) (photos?|videos?|audios?|documents?|archives?|files?)$/, (m) => {
      const one = m[1] === '1';
      const kind = m[2].replace(/s$/, '');
      return `${m[1]} ${({ photo: one ? 'foto' : 'fotos', video: one ? 'vídeo' : 'vídeos', audio: 'áudio', document: one ? 'documento' : 'documentos', archive: one ? 'arquivo' : 'arquivos', file: one ? 'ficheiro' : 'ficheiros' })[kind]}`;
    }],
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

  const CATALOGS = (typeof window !== 'undefined' && window.HandDropLangs) || {};
  const LANGS = [
    { code: 'en', name: 'English', dir: 'ltr' },
    { code: 'pt', name: 'Português', dir: 'ltr' },
    ...Object.keys(CATALOGS).map((code) => ({
      code,
      name: CATALOGS[code].name || code,
      dir: CATALOGS[code].dir || 'ltr',
    })),
  ];
  const BY_CODE = Object.fromEntries(LANGS.map((item) => [item.code, item]));
  const COOKIE = 'hd_lang';
  const KEY = 'handdrop.lang';

  const matchLanguage = (value) => {
    if (!value) return '';
    const lower = String(value).toLowerCase().replace(/_/g, '-');
    const exact = LANGS.find((item) => item.code.toLowerCase() === lower);
    if (exact) return exact.code;
    const base = lower.split('-')[0];
    if (base === 'zh') return BY_CODE['zh-CN'] ? 'zh-CN' : '';
    return BY_CODE[base] ? base : '';
  };

  const stored = (() => {
    try { return localStorage.getItem(KEY); } catch { return ''; }
  })();
  const cookie = (document.cookie.match(/(?:^|; )hd_lang=([^;]+)/) || [])[1] || '';
  const preferred = (navigator.languages && navigator.languages.length)
    ? navigator.languages
    : [navigator.language || 'en'];
  let lang = matchLanguage(stored)
    || matchLanguage(decodeURIComponent(cookie))
    || preferred.map(matchLanguage).find(Boolean)
    || 'en';

  const info = () => CATALOGS[lang] || {};
  const dictFor = (code) => (code === 'pt' ? PT : (CATALOGS[code] && CATALOGS[code].dict) || {});

  // Count and name rules carry values a fixed key cannot. The regexes are
  // English (the source language); each catalogue supplies the sentence in its
  // own word order, with {1}, {2}, {3} standing for the captured parts.
  const pluralRules = new Map();
  const nounForm = (catalogue, key, count) => {
    const forms = catalogue.nouns && catalogue.nouns[key];
    if (!forms) return '';
    if (!pluralRules.has(lang)) pluralRules.set(lang, new Intl.PluralRules(lang === 'pt' ? 'pt-PT' : lang));
    const form = pluralRules.get(lang).select(Number(count));
    return forms[form] || forms.other || forms.one || '';
  };

  const fill = (template, match, catalogue) => template.replace(/\{(\d)\}/g, (whole, digit) => {
    const index = Number(digit);
    let value = match[index] == null ? '' : match[index];
    if (index === 2 && catalogue.nouns) {
      const noun = {
        file: 'file', files: 'file', photo: 'photo', photos: 'photo',
        video: 'video', videos: 'video', audio: 'audio',
        document: 'document', documents: 'document',
        archive: 'archive', archives: 'archive', try: 'try', tries: 'try',
      }[value];
      if (noun) {
        value = nounForm(catalogue, noun, match[1]);
      }
    }
    if (index === 1 && catalogue.themes && catalogue.themes[value]) {
      value = catalogue.themes[value];
    }
    return value;
  });

  const translate = (value) => {
    if (typeof value !== 'string' || lang === 'en') return value;
    const key = value.trim();
    if (!key) return value;
    const dict = dictFor(lang);
    if (Object.prototype.hasOwnProperty.call(dict, key)) {
      return value.replace(key, dict[key]);
    }
    if (lang === 'pt') {
      for (const [pattern, build] of RULES) {
        const match = key.match(pattern);
        if (match) return value.replace(key, build(match));
      }
      return value;
    }
    for (let i = 0; i < RULES.length; i++) {
      const match = key.match(RULES[i][0]);
      if (!match) continue;
      // A bare count ("5 files") takes the noun form the language uses after
      // that number; the sentence templates have it baked in.
      if (i === 22 && info().nouns && (info().nouns.file.few || info().nouns.file.many)) {
        const out = `${match[1]} ${nounForm(info(), 'file', match[1])}`;
        return value.replace(key, out);
      }
      const out = info().rules && info().rules[i] ? fill(info().rules[i], match, info()) : '';
      if (out) return value.replace(key, out);
    }
    return value;
  };

  const ATTRS = ['placeholder', 'aria-label', 'title', 'alt', 'value'];
  const SKIP = /^(HandDrop|Hand|Drop|PDF|HEIC|iPhone|Android|ZIP|Wi-Fi|QR|\d.*)$/;
  const checkMode = () => new URLSearchParams(location.search).has('i18n');
  const titleSource = document.title;

  // Every node keeps the English source it was born with, so switching
  // language restores that source and translates it again in place. Pages that
  // rewrite a line (a countdown, an error) simply hand us a new source.
  const rememberText = (node) => {
    if (node.__hdSrc === undefined) {
      node.__hdSrc = node.nodeValue;
    } else if (node.nodeValue !== node.__hdOut && node.nodeValue !== node.__hdSrc) {
      node.__hdSrc = node.nodeValue;
    }
  };

  const translateAttrs = (node) => {
    if (!node || node.nodeType !== 1) return;
    const source = node.__hdSrcAttrs || (node.__hdSrcAttrs = {});
    const out = node.__hdOutAttrs || (node.__hdOutAttrs = {});
    for (const attr of ATTRS) {
      if (!node.hasAttribute(attr)) continue;
      const current = node.getAttribute(attr);
      if (source[attr] === undefined || (current !== out[attr] && current !== source[attr])) {
        source[attr] = current;
      }
      const next = translate(source[attr]);
      out[attr] = next;
      if (current !== next) node.setAttribute(attr, next);
    }
  };

  const translateNode = (node, mark) => {
    if (node.nodeType === 3) {
      if (node.__hdOut !== undefined && node.nodeValue === node.__hdOut) return;
      rememberText(node);
      const out = translate(node.__hdSrc);
      node.__hdOut = out;
      if (node.nodeValue !== out) node.nodeValue = out;
      if (mark && out === node.__hdSrc && lang !== 'en'
        && /\p{L}{3,}/u.test(node.nodeValue.trim()) && !SKIP.test(node.nodeValue.trim())) {
        node.parentElement?.setAttribute('data-i18n-missing', '1');
      }
      return;
    }
    if (node.nodeType !== 1) return;
    if (node.hasAttribute && node.hasAttribute('data-i18n-skip')) return;
    translateAttrs(node);
    for (const child of node.childNodes) translateNode(child, mark);
  };

  const apply = (mark) => translateNode(document.body, mark);

  const restore = (node) => {
    if (node.nodeType === 3) {
      if (node.__hdSrc !== undefined) {
        node.nodeValue = node.__hdSrc;
        node.__hdOut = undefined;
      }
      return;
    }
    if (node.nodeType !== 1) return;
    if (node.__hdSrcAttrs) {
      for (const attr of ATTRS) {
        if (node.__hdSrcAttrs[attr] !== undefined) node.setAttribute(attr, node.__hdSrcAttrs[attr]);
      }
    }
    node.__hdOutAttrs = {};
    for (const child of node.childNodes) restore(child);
  };

  const observer = new MutationObserver((records) => {
    for (const record of records) {
      if (record.type === 'characterData') translateNode(record.target, checkMode());
      if (record.type === 'attributes') translateAttrs(record.target);
      for (const node of record.addedNodes) translateNode(node, checkMode());
    }
  });

  const paint = (mark) => {
    document.documentElement.lang = lang === 'pt' ? 'pt-PT' : lang;
    document.documentElement.dir = (BY_CODE[lang] && BY_CODE[lang].dir) || 'ltr';
    document.title = translate(titleSource);
    apply(mark);
  };

  const rememberChoice = (code) => {
    try { localStorage.setItem(KEY, code); } catch { /* private mode */ }
    document.cookie = `${COOKIE}=${code}; path=/; max-age=31536000; samesite=lax`;
  };

  // The PC's own page also remembers the choice on the server, which is what
  // the next scanned phone receives before it has a cookie of its own.
  const tellPC = (code) => {
    if (!document.body || !document.body.hasAttribute('data-pc-language')) return;
    fetch('/api/language', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ language: code }),
    }).catch(() => { /* the page still switched; the PC preference can retry */ });
  };

  const setLanguage = (code) => {
    if (!BY_CODE[code] || code === lang) return;
    lang = code;
    rememberChoice(code);
    restore(document.body);
    paint(checkMode());
    tellPC(code);
    const select = document.querySelector('.langSelect');
    if (select && select.value !== code) select.value = code;
    window.dispatchEvent(new CustomEvent('hd:lang', { detail: { lang: code } }));
  };

  const mountSelect = () => {
    const host = document.querySelector('.brand') || document.querySelector('.topbar');
    if (!host || host.querySelector('.langSelect')) return;
    const select = document.createElement('select');
    select.className = 'langSelect';
    select.setAttribute('aria-label', 'Language');
    for (const item of LANGS) {
      const option = document.createElement('option');
      option.value = item.code;
      option.textContent = item.name;
      option.lang = item.code === 'pt' ? 'pt-PT' : item.code;
      select.append(option);
    }
    select.value = lang;
    select.addEventListener('change', () => setLanguage(select.value));
    host.append(select);
  };

  const mount = () => {
    paint(checkMode());
    observer.observe(document.body, {
      childList: true, subtree: true, characterData: true,
      attributes: true, attributeFilter: ATTRS,
    });
    mountSelect();
  };

  if (document.readyState === 'loading') {
    document.addEventListener('DOMContentLoaded', mount);
  } else {
    mount();
  }

  window.HandDropI18n = {
    get lang() { return lang; },
    t: translate,
    apply,
    setLanguage,
    languages: LANGS,
    PT,
    RULES,
  };
})();
