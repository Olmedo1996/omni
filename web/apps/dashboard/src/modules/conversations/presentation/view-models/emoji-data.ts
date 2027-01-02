// Spec 0084: the emojis of the picker, with words to find them in Spanish and English. A short,
// chosen list, not all of Unicode: what a support team sends, loaded only when the picker opens.
// Each line: the emoji, then its words.

export type EmojiGroup = 'smileys' | 'gestures' | 'hearts' | 'work' | 'food' | 'nature' | 'travel' | 'symbols';

export const EMOJI_GROUPS: readonly EmojiGroup[] = [
  'smileys',
  'gestures',
  'hearts',
  'work',
  'food',
  'nature',
  'travel',
  'symbols',
];

const RAW: Record<EmojiGroup, string> = {
  smileys: `😀 sonrisa feliz grin smile happy
😃 sonrisa alegre smile joy
😄 risa contento laugh happy
😁 dientes sonrisa grin teeth
😆 carcajada risa laughing
😅 sudor alivio nervioso sweat relief
😂 llorar de risa lágrimas joy tears lol
🤣 revolcarse de risa rofl
🙂 sonrisa leve slight smile
🙃 al revés upside down
😉 guiño wink
😊 sonrojado amable blush
😇 angel inocente halo innocent
🥰 enamorado corazones love hearts
😍 ojos de corazón heart eyes
🤩 estrellas asombro star struck
😘 beso kiss
😋 rico delicioso yum
😛 lengua tongue
😜 guiño lengua crazy wink
🤪 loco zany
🤗 abrazo hug
🤭 ups tapa boca oops
🤫 silencio secreto shush
🤔 pensando duda thinking
🤐 callado zipper
🤨 ceja sospecha raised eyebrow
😐 neutral serio neutral
😑 sin expresión expressionless
😶 sin palabras no mouth
😏 pícaro smirk
😒 aburrido molesto unamused
🙄 ojos en blanco eye roll
😬 mueca incómodo grimace awkward
😌 aliviado tranquilo relieved
😔 triste pensativo pensive sad
😪 sueño sleepy
😴 dormido sleeping
😷 enfermo barbijo mask sick
🤒 fiebre fever
🤧 estornudo sneeze
🥵 calor hot
🥶 frío cold
😵 mareado dizzy
🤯 explota la cabeza mind blown
🤠 vaquero cowboy
🥳 fiesta celebrar party
😎 lentes genial cool sunglasses
🤓 nerd empollón nerd
🧐 monóculo investigar monocle
😕 confundido confused
😟 preocupado worried
🙁 triste leve slightly frowning
😮 sorpresa asombro surprised
😯 callado sorprendido hushed
😲 asombrado astonished
😳 sonrojado vergüenza flushed
🥺 por favor ojos pleading
😢 llorar triste cry sad
😭 llanto sollozo sob
😱 susto miedo scream fear
😖 frustrado confounded
😣 aguantando persevere
😞 decepcionado disappointed
😓 sudor frío downcast sweat
😩 cansado agotado weary
😫 harto tired
🥱 bostezo yawn
😤 triunfo bufido huff
😡 enojado furioso angry rage
😠 molesto enojo angry
🤬 insultos cursing
💀 calavera muerto skull dead
💩 caca poop
🤡 payaso clown
👻 fantasma ghost
👽 extraterrestre alien
🤖 robot bot robot`,
  gestures: `👋 hola chau saludo wave hello bye
🤚 mano alzada raised hand
✋ alto mano stop hand
🖐️ mano abierta hand splayed
👌 perfecto ok okay perfect
🤌 pellizco italiano pinched
🤏 poquito pinch little
✌️ paz victoria peace victory
🤞 dedos cruzados suerte fingers crossed luck
🤟 te quiero love you gesture
🤘 rock cuernos rock on
🤙 llámame call me shaka
👈 izquierda point left
👉 derecha point right
👆 arriba point up
👇 abajo point down
☝️ uno atención index up
👍 bien me gusta sí like yes thumbs up
👎 mal no me gusta dislike thumbs down
✊ puño fist
👊 puñetazo choque fist bump
👏 aplausos bravo clap applause
🙌 celebrar manos arriba raise hands hooray
👐 manos abiertas open hands
🤲 palmas palms up
🤝 acuerdo trato apretón handshake deal
🙏 gracias por favor rezar thanks please pray
✍️ escribir writing
💪 fuerza músculo strong muscle
🫶 corazón con manos heart hands
👀 mirar ojos look eyes
🧠 cerebro idea brain
🙋 levanto la mano raising hand
🤷 no sé encogerse shrug
🤦 facepalm palma cara facepalm
🙇 reverencia disculpa bow sorry
💁 información tip info
🙆 de acuerdo ok gesture
🙅 no prohibido no gesture`,
  hearts: `❤️ corazón rojo amor heart love red
🧡 corazón naranja orange heart
💛 corazón amarillo yellow heart
💚 corazón verde green heart
💙 corazón azul blue heart
💜 corazón violeta purple heart
🖤 corazón negro black heart
🤍 corazón blanco white heart
🤎 corazón marrón brown heart
💔 corazón roto broken heart
❣️ corazón exclamación heart exclamation
💕 dos corazones two hearts
💞 corazones girando revolving hearts
💓 corazón latiendo beating heart
💗 corazón creciendo growing heart
💖 corazón brillante sparkling heart
💘 flechazo cupido cupid
💝 regalo corazón gift heart
💋 beso labios kiss lips
🌹 rosa flor rose`,
  work: `✅ hecho listo check done
☑️ marcado check box
✔️ visto check mark
❌ error no cruz cross wrong
❎ cruz cross mark
⚠️ atención advertencia warning
⏳ esperando reloj arena hourglass waiting
⌛ tiempo reloj de arena hourglass done
⏰ alarma despertador alarm
🕐 hora reloj clock time
📅 calendario fecha calendar date
🗓️ agenda calendar
📆 calendario tear-off calendar
📌 fijar chincheta pin
📍 ubicación lugar location pin
📎 clip adjunto paperclip attach
📝 nota escribir memo note
📄 documento página document page
📃 página rollo page curl
📋 portapapeles lista clipboard
📁 carpeta folder
📂 carpeta abierta open folder
🗂️ fichero index dividers
📊 gráfico barras chart bar
📈 sube crecimiento chart up growth
📉 baja caída chart down
💼 maletín trabajo briefcase work
🖥️ computadora desktop computer
💻 notebook laptop computer
⌨️ teclado keyboard
🖨️ impresora printer
📱 celular teléfono mobile phone
☎️ teléfono telephone
📞 llamada phone call
📧 correo email mail
✉️ sobre carta envelope letter
📨 correo entrante incoming envelope
📦 paquete caja envío package box shipping
🏷️ etiqueta precio tag label
💰 dinero bolsa money bag
💵 billete dólar dollar bill
💳 tarjeta pago card payment
🧾 recibo factura receipt invoice
🔑 llave clave key
🔒 candado seguro lock
🔓 abierto unlock
🔍 buscar lupa search magnifying
💡 idea foco bulb idea
🔧 llave herramienta wrench tool
🔨 martillo hammer
⚙️ ajustes engranaje gear settings
🛠️ herramientas reparar tools
🚀 lanzamiento cohete rocket launch
🎯 objetivo meta target goal
🏆 trofeo premio trophy win
🎉 felicitaciones fiesta party tada congrats
🎊 confeti confetti
🎁 regalo gift present
📣 anuncio megáfono announcement
🔔 campana aviso bell notification
🔕 silencio sin aviso mute bell`,
  food: `☕ café coffee
🍵 té tea
🧉 mate mate
🍺 cerveza beer
🍷 vino wine
🥂 brindis cheers toast
🍕 pizza pizza
🍔 hamburguesa burger
🌭 pancho hot dog
🌮 taco taco
🥗 ensalada salad
🍝 pasta fideos pasta
🍣 sushi sushi
🍰 torta pastel cake
🎂 cumpleaños torta birthday cake
🍪 galleta cookie
🍫 chocolate chocolate
🍎 manzana apple
🍌 banana plátano banana
🍓 frutilla fresa strawberry
🥑 palta aguacate avocado
🍞 pan bread
🧀 queso cheese
🥩 carne asado meat
🍿 pochoclo palomitas popcorn`,
  nature: `☀️ sol soleado sun sunny
🌤️ sol nubes partly sunny
⛅ nublado cloudy
🌧️ lluvia rain
⛈️ tormenta storm
❄️ nieve copo snow
🌈 arcoíris rainbow
🔥 fuego genial fire hot lit
💧 gota agua drop water
🌊 ola mar wave sea
🌱 brote planta seedling
🌳 árbol tree
🌸 flor cerezo blossom
🌻 girasol sunflower
🍀 trébol suerte clover luck
🐶 perro dog
🐱 gato cat
🐴 caballo horse
🐮 vaca cow
🐷 cerdo pig
🐔 gallina chicken
🐦 pájaro bird
🦋 mariposa butterfly
🐝 abeja bee
🐢 tortuga lento turtle slow
🌍 mundo tierra world earth
🌙 luna noche moon night
⭐ estrella star
✨ brillo destellos sparkles`,
  travel: `🚗 auto coche car
🚕 taxi taxi
🚌 colectivo bus bus
🚚 camión envío truck delivery
🏍️ moto motorcycle
🚲 bicicleta bicycle
✈️ avión vuelo plane flight
🚢 barco ship
🏠 casa hogar house home
🏢 oficina edificio office building
🏪 tienda negocio store shop
🏥 hospital hospital
🏦 banco bank
🏫 escuela school
⛪ iglesia church
🗺️ mapa map
🧳 valija equipaje luggage
🏖️ playa vacaciones beach vacation
⛰️ montaña mountain
🏁 llegada meta finish flag
🇵🇾 paraguay bandera paraguay flag
🇦🇷 argentina bandera argentina flag
🇧🇷 brasil bandera brazil flag
🇺🇾 uruguay bandera uruguay flag
🇨🇱 chile bandera chile flag
🇧🇴 bolivia bandera bolivia flag
🇲🇽 méxico bandera mexico flag
🇪🇸 españa bandera spain flag
🇺🇸 estados unidos bandera usa flag`,
  symbols: `💯 cien perfecto hundred perfect
‼️ importante exclamación double exclamation
❓ pregunta question
❔ pregunta blanca white question
❗ exclamación exclamation
➕ más plus
➖ menos minus
➡️ flecha derecha arrow right
⬅️ flecha izquierda arrow left
⬆️ flecha arriba arrow up
⬇️ flecha abajo arrow down
🔄 actualizar repetir refresh repeat
🔁 repetir repeat
🆕 nuevo new
🆗 ok okay
🆓 gratis free
🔝 arriba top
🔴 rojo círculo red circle
🟠 naranja círculo orange circle
🟡 amarillo círculo yellow circle
🟢 verde círculo green circle
🔵 azul círculo blue circle
⚫ negro círculo black circle
⚪ blanco círculo white circle
🚫 prohibido prohibited
⛔ no entrar no entry
♻️ reciclar recycle
©️ copyright copyright
®️ registrado registered
™️ marca trade mark
#️⃣ numeral hashtag
1️⃣ uno one
2️⃣ dos two
3️⃣ tres three
4️⃣ cuatro four
5️⃣ cinco five`,
};

export interface Emoji {
  char: string;
  words: string;
}

function parse(raw: string): Emoji[] {
  return raw.split('\n').map((line) => {
    const space = line.indexOf(' ');
    return { char: line.slice(0, space), words: line.slice(space + 1) };
  });
}

export const EMOJIS: Record<EmojiGroup, Emoji[]> = Object.fromEntries(
  EMOJI_GROUPS.map((g) => [g, parse(RAW[g])]),
) as Record<EmojiGroup, Emoji[]>;

/** Folds accents and case so «corazon» finds «corazón». */
export function fold(s: string): string {
  return s
    .normalize('NFD')
    .replace(/\p{Diacritic}/gu, '')
    .toLowerCase();
}

/** The emojis whose words start with every word of the query, in the order of the groups. */
export function searchEmojis(query: string, limit = 60): Emoji[] {
  const terms = fold(query).split(/\s+/).filter(Boolean);
  if (terms.length === 0) return [];
  const out: Emoji[] = [];
  for (const g of EMOJI_GROUPS) {
    for (const e of EMOJIS[g]) {
      const words = fold(e.words).split(' ');
      if (terms.every((t) => words.some((w) => w.startsWith(t)))) {
        out.push(e);
        if (out.length >= limit) return out;
      }
    }
  }
  return out;
}

const RECENT_KEY = 'omni.emoji.recent';
const RECENT_MAX = 16;

/** The emojis the person used last, newest first. */
export function recentEmojis(storage: Pick<Storage, 'getItem'> | undefined = globalThis.localStorage): string[] {
  try {
    const v = JSON.parse(storage?.getItem(RECENT_KEY) ?? '[]') as unknown;
    return Array.isArray(v) ? v.filter((x): x is string => typeof x === 'string').slice(0, RECENT_MAX) : [];
  } catch {
    return [];
  }
}

/** Puts an emoji first among the recent ones. */
export function rememberEmoji(
  char: string,
  storage: Pick<Storage, 'getItem' | 'setItem'> | undefined = globalThis.localStorage,
): void {
  try {
    const next = [char, ...recentEmojis(storage).filter((c) => c !== char)].slice(0, RECENT_MAX);
    storage?.setItem(RECENT_KEY, JSON.stringify(next));
  } catch {
    // A full or blocked storage only loses the recent list.
  }
}
