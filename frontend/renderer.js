console.log('TikTok Live Monitor Renderer Loaded');

// Live fixada no momento da conexão (usada pelo Sorteio na query ?live=):
// declarada no topo porque os estados de conexão a manipulam cedo no boot.
let sorteioLivePin = '';

// Tradução dos nomes de presentes para PT-BR (mesma fonte do backend gifts.js)
const GIFT_TRANSLATIONS = {
    "rose": "Rosa",
    "heart": "Coração",
    "hand heart": "Coração de Mão",
    "finger heart": "Coração de Dedo",
    "love heart": "Coração de Amor",
    "beating heart": "Coração Batendo",
    "heartbeat": "Batimento",
    "sunglasses": "Óculos de Sol",
    "mirror": "Espelho",
    "cap": "Boné",
    "hat": "Chapéu",
    "money gun": "Metralhadora de Dinheiro",
    "galaxy": "Galáxia",
    "lion": "Leão",
    "helicopter": "Helicóptero",
    "race car": "Carro de Corrida",
    "sports car": "Carro Esportivo",
    "rocket": "Foguete",
    "confetti": "Confete",
    "fireworks": "Fogos de Artifício",
    "disc": "Disco",
    "disco": "Discoteca",
    "gift box": "Caixa de Presente",
    "present box": "Caixa de Presente",
    "handbag": "Bolsa",
    "crown": "Coroa",
    "castle": "Castelo",
    "whale": "Baleia",
    "dolphin": "Golfinho",
    "star": "Estrela",
    "microphone": "Microfone",
    "mic": "Microfone",
    "basketball": "Basquete",
    "football": "Futebol Americano",
    "soccer": "Futebol",
    "love bang": "Bomba de Amor",
    "love letter": "Carta de Amor",
    "i love you": "Eu Te Amo",
    "applause": "Palmas",
    "a shard of hope": "Um Fragmento de Esperança",
    "accelerator crown": "Coroa Aceleradora",
    "adam’s dream": "O Sonho de Adam",
    "alien buddy": "Amigo Alienígena",
    "amped up": "Animadinho",
    "amusement park": "Parque de Diversões",
    "animal band": "Banda Animal",
    "arabian cheetah": "Guepardo Árabe",
    "arcane card": "Carta Arcana",
    "arepas": "Arepas",
    "astrobear": "Urso Astro",
    "aurora groove": "Groove Aurora",
    "autumn leaves": "Folhas de Outono",
    "autumn picnic": "Piquenique de Outono",
    "baby chicks": "Pintinhos",
    "baby hippo": "Hipopotaminho",
    "backing monkey": "Macaco de Apoio",
    "baglama": "Baglama",
    "balloon crown": "Coroa de Balão",
    "banana peel": "Casca de Banana",
    "bat headwear": "Chapeuzinho de Morcego",
    "batting cutie": "Doce Batedor",
    "battle champion": "Campeão da Batalha",
    "batwing hat": "Chapéu de Asa de Morcego",
    "beach date": "Encontro na Praia",
    "beach day": "Dia de Praia",
    "beach maracas": "Maracas de Praia",
    "beat wings": "Asas de Batida",
    "become kitten": "Vira Gatinho",
    "beijo": "Beijo",
    "big shout out": "Saudação Especial",
    "black paw": "Pata Preta",
    "black wolf": "Lobo Preto",
    "blast drum": "Tambor Explosivo",
    "bloom brass": "Sopro Florescente",
    "bloom melody": "Melodia Florescente",
    "blooming heart": "Coração Florescendo",
    "blooming ribbons": "Laços Florescentes",
    "blossom fairy": "Fada das Flores",
    "blow a kiss": "Sopro de Beijo",
    "blow rosy kisses": "Sopro de Beijos da Rosie",
    "blue lightning": "Relâmpago Azul",
    "boné": "Boné",
    "bounce speakers": "Caixas de Som Saltitantes",
    "bouquet flower": "Buquê de Flores",
    "bowknot": "Laço",
    "box of destiny": "Caixa do Destino",
    "boxing gloves": "Luvas de Boxe",
    "bravo!": "Bravo!",
    "brazilian vibe cap": "Boné Vibe Brasileira",
    "brown paw": "Pata Marrom",
    "bubble gum": "Balinha",
    "bubbly kiss": "Beijo Espumante",
    "budding heart": "Coração Brota",
    "bunny crown": "Coroa de Coelhinho",
    "bunny dj": "DJ Coelhinho",
    "butterfly for you": "Borboleta Para Você",
    "butterfly vibe": "Vibe Borboleta",
    "by the glaziers": "Pelos Vidraceiros",
    "cactus shuffle": "Shuffle de Cacto",
    "café": "Café",
    "cake slice": "Fatia de Bolo",
    "candy blast": "Explosão de Doces",
    "candy bouquet": "Buquê de Doces",
    "candy loot": "Saque de Doces",
    "candy puffs": "Sonhos de Doces",
    "captured vocals": "Vocais Capturados",
    "capybara": "Capivara",
    "carro esportivo": "Carro Esportivo",
    "castle fantasy": "Fantasia de Castelo",
    "caterpillar chaos": "Caos da Lagarta",
    "catrina": "Catrina",
    "celebration hat": "Chapéu de Celebração",
    "celebration tape": "Fita de Celebração",
    "celebration time": "Hora da Celebração",
    "cello romance": "Romance de Cello",
    "charmer bow": "Laço Encantador",
    "chasing the dream": "Perseguindo o Sonho",
    "chatting popcorn": "Pipoca Tagarela",
    "cheeky pup": "Filhote Travesso",
    "cheer for you": "Torcida Para Você",
    "cheer mic": "Microfone de Torcida",
    "cheer you up": "Te Animando",
    "cheering crab": "Caranguejo Torcedor",
    "cheering towel": "Toalha de Torcida",
    "cheetah": "Guepardo",
    "chick stampede": "Esmagamento de Pintinhos",
    "chirpy kisses": "Beijos Chirotantes",
    "chocolate": "Chocolate",
    "chopin in the rain": "Chopin na Chuva",
    "chrono rewinder": "Rebobinador do Tempo",
    "city pop": "City Pop",
    "clap clap": "Clap Clap",
    "cloud dj": "DJ das Nuvens",
    "clover hat": "Chapéu de Trevo",
    "clown boogie": "Boogie de Palhaço",
    "club cheers": "Brindes do Clube",
    "club music": "Música do Clube",
    "club power": "Poder do Clube",
    "club victory": "Vitória do Clube",
    "coco": "Coco",
    "coconut drink": "Bebida de Coco",
    "coconut juice": "Suco de Coco",
    "coffee magic": "Magia do Café",
    "colorful wings": "Asas Coloridas",
    "come on!": "Vamos!",
    "community gift": "Presente da Comunidade",
    "community heart": "Coração da Comunidade",
    "community legends": "Lendas da Comunidade",
    "community power": "Poder da Comunidade",
    "community rally": "Aclamação da Comunidade",
    "community style": "Estilo da Comunidade",
    "confete": "Confete",
    "confetti bear": "Urso de Confete",
    "congratulations": "Parabéns",
    "cooper flies home": "Cooper Voa Para Casa",
    "coração": "Coração",
    "coração batendo": "Coração Batendo",
    "coração de dedo": "Coração de Dedo",
    "coração de mão": "Coração de Mão",
    "coral": "Coral",
    "corgi": "Corgi",
    "corgi's drone show": "Show de Drone do Corgi",
    "coroa": "Coroa",
    "courage potion": "Poção de Coragem",
    "cow-napping": "Roubo de Vaca",
    "cozy xmas set": "Kit Natal Aconchegante",
    "craft dreamer": "Sonhador Artesão",
    "creeper": "Creeper",
    "crocodile": "Crocodilo",
    "crowd cheering": "Torcida da Multidão",
    "crystal dreams": "Sonhos de Cristal",
    "crystal heart": "Coração de Cristal",
    "cub on clouds": "Filhote nas Nuvens",
    "cupid koala": "Koala Cupido",
    "cyber roar": "Rugido Cibernético",
    "daylight debut": "Estreia ao Sol",
    "desert blitzy": "Blitzy do Deserto",
    "desert cooper": "Cooper do Deserto",
    "desert diny": "Diny do Deserto",
    "desert survivals": "Sobreviventes do Deserto",
    "desert tom": "Tom do Deserto",
    "desert wolf": "Lobo do Deserto",
    "devoted heart": "Coração Devoto",
    "diamond flight": "Voo de Diamante",
    "diamond gun": "Pistola de Diamante",
    "diamond shield": "Escudo de Diamante",
    "diamond tree": "Árvore de Diamante",
    "divine fingers": "Dedos Divinos",
    "dj glasses": "Óculos de DJ",
    "dj set": "DJ Set",
    "dj wave": "Onda DJ",
    "djembe master": "Mestre Djembe",
    "doll new year greeting": "Saudação de Ano Novo da Boneca",
    "doughnut": "Donut",
    "dragon crown": "Coroa de Dragão",
    "dragon flame": "Chama do Dragão",
    "dream big": "Sonhe Grande",
    "dream ride": "Viagem dos Sonhos",
    "dreamy hat": "Chapéu Sonhador",
    "dreamy strings": "Cordas Sonhadoras",
    "drum genius": "Gênio do Tambor",
    "drum hamster": "Hamster Tamborilador",
    "drum pop": "Pop de Tambor",
    "duit raya": "Duit Raya",
    "dynamic music": "Música Dinâmica",
    "echo mom": "Mãe Eco",
    "eid gift box": "Caixa de Presente do EID",
    "electro vibes": "Vibes Eletrônicas",
    "electronic love song": "Canção de Amor Eletrônica",
    "ellie the elephant": "Ellie, a Elefanta",
    "encore clap": "Palmas do Bis",
    "encore ticket": "Ingresso de Bis",
    "energy capsule": "Cápsula de Energia",
    "epic pianist": "Pianista Épico",
    "exclusive spark": "Faísca Exclusiva",
    "face-pulling": "Puxando o Rosto",
    "fairy hide": "Disfarce de Fada",
    "fairy locket": "Medalhão de Fada",
    "fairy wings": "Asas de Fada",
    "falcon": "Falcão",
    "fan cat": "Gato Torcedor",
    "fandom cheer": "Torcida FANDOM",
    "fandom fan": "Fã FANDOM",
    "fandom fever": "Febre FANDOM",
    "fandom stamp": "Carimbo FANDOM",
    "fantastic fly love": "Voo do Amor Fantástico",
    "feather mask": "Máscara de Pena",
    "feather tiara": "Tiara de Pena",
    "fênix": "Fênix",
    "festival bracelet": "Pulseira do Festival",
    "fiery dragon": "Dragão Flamejante",
    "fiesta accordion": "Acordeão de Festa",
    "fire phoenix": "Fênix de Fogo",
    "firelight kingdom": "Reino da Luz do Fogo",
    "firepit blitzy": "Blitzy da Fogueira",
    "firepit cooper": "Cooper da Fogueira",
    "firepit diny": "Diny da Fogueira",
    "firepit tom": "Tom da Fogueira",
    "flamingo floaty": "Flamingo Flutuante",
    "flamingo groove": "Groove do Flamingo",
    "floating octopus": "Polvo Flutuante",
    "floral serenade": "Serenata Floral",
    "flower headband": "Tiara de Flores",
    "flower show": "Show de Flores",
    "fluffy buddies": "Amigos Fofochos",
    "fly love": "Voo do Amor",
    "flying jets": "Jatos Voadores",
    "fogos de artifício": "Fogos de Artifício",
    "fondue": "Fondue",
    "forest beginnings": "Começos da Floresta",
    "forest elf": "Elfo da Floresta",
    "forever rosa": "Rosa Para Sempre",
    "fox legend": "Lenda da Raposa",
    "freestyle": "Freestyle",
    "friendship necklace": "Colar de Amizade",
    "frog conductor": "Sapo Regente",
    "fruit friends": "Amigos Frutinhas",
    "fully bloomed sakura": "Sakura em Plena Florescimento",
    "funky hatter": "Chapéu Funky",
    "futebol americano": "Futebol Americano",
    "future city": "Cidade do Futuro",
    "future encounter": "Encontro do Futuro",
    "future journey": "Jornada do Futuro",
    "g.o.a.t. busker": "Músico de Rua G.O.A.T.",
    "galáxia": "Galáxia",
    "galaxy's bestest": "Amizade Galáctica",
    "garland headpiece": "Adorno de Flores",
    "gate to treasure": "Porta do Tesouro",
    "gem gun": "Pistola de Joias",
    "getting ready": "Preparando",
    "gingerbread man": "Homem de Biscoito",
    "girafa": "Girafa",
    "glorious chef": "Chef Glorioso",
    "glow stick": "Bastão Luminoso",
    "go hamster": "Vai, Hamster!",
    "go home": "Vá Para Casa",
    "go popular": "Vai Virar Popular",
    "goal highlight-us": "Golaço em Destaque (US)",
    "gold necklace": "Colar Dourado",
    "golden gallop": "Galope Dourado",
    "good job": "Bom Trabalho",
    "gorilla": "Gorila",
    "grand prix stage": "Palco Grand Prix",
    "grand show": "Show Grandioso",
    "greeting card": "Cartão de Saudação",
    "greeting heart": "Coração de Saudação",
    "groove clarinet": "Clarineta Groove",
    "groove guitar": "Guitarra Groove",
    "groove straw": "Canudo Groove",
    "guanajuato": "Guanajuato",
    "guarda-chuva": "Guarda-Chuva",
    "guardian's pledge": "Juramento do Guardião",
    "gyeongbokgung": "Gyeongbokgung",
    "halloween fun hat": "Chapéu Divertido de Halloween",
    "hands up": "Mãos Para Cima",
    "hanging lights": "Luzes Penduradas",
    "happy party": "Festa Alegre",
    "hat and mustache": "Chapéu e Bigode",
    "hat of joy": "Chapéu da Alegria",
    "health potion": "Poção de Vida",
    "heart gaze": "Olhar de Coração",
    "heart guitar": "Guitarra de Coração",
    "heart hood": "Capuz de Coração",
    "heart me": "Me Ama",
    "heart my earthling": "Amo Minha Terrestre",
    "heartbeat keys": "Teclas de Batida",
    "heartbeats": "Batimentos",
    "hearts": "Corações",
    "here we go": "Vamos Lá",
    "hero landing": "Pouso Heroico",
    "hi! rosie!": "Oi! Rosie!",
    "hip-hop hen": "Galinha Hip-Hop",
    "hive escape": "Fuga da Colmeia",
    "honey strummer": "Dedilhado Meloso",
    "hug it better": "Abraço Melhor",
    "hydrangea sea": "Mar de Hortênsias",
    "i like what i see": "Gosto do Que Vejo",
    "ice cream cone": "Sorvete de Cone",
    "ice cream mic": "Microfone de Sorvete",
    "ice cream truck": "Caminhão de Sorvete",
    "ignition check": "Checagem de Partida",
    "infinite heart": "Coração Infinito",
    "interstellar": "Interestelar",
    "interstellar trek": "Viagem Interestelar",
    "intimacy": "Intimidade",
    "invincible hammer": "Martelo Invencível",
    "it's match time": "É Hora do Jogo",
    "join butterflies": "Junte-se às Borboletas",
    "joker ball": "Bola do Coringa",
    "jollie the joy bean": "Jollie, o Feijão da Alegria",
    "jollie's community": "Comunidade da Jollie",
    "jollie's heartland": "Terra do Coração da Jollie",
    "journey pass": "Passe de Jornada",
    "joy floats": "Flutuações da Alegria",
    "juicy cap": "Boné Suculento",
    "julius the champion": "Julius, o Campeão",
    "jungle blitzy": "Blitzy da Selva",
    "jungle cooper": "Cooper da Selva",
    "jungle diny": "Diny da Selva",
    "jungle tom": "Tom da Selva",
    "kangaroo": "Canguru",
    "key master": "Mestre das Teclas",
    "kicker challenge": "Desafio do Batedor",
    "kindom of night": "Reino da Noite",
    "king leonardo": "Rei Leonardo",
    "kitten kneading": "Gatinho Sovando",
    "knight": "Cavaleiro",
    "kudos for my star": "Elogios Para Minha Estrela",
    "labor power": "Poder do Trabalho",
    "last riff roar": "Último Rugido do Riff",
    "laughing taco": "Taco Risonho",
    "league ball": "Bola da Liga",
    "league countdown": "Contagem Regressiva da Liga",
    "league fandom": "Fandom da Liga",
    "league trophy": "Troféu da Liga",
    "leão": "Leão",
    "legend marcellus": "Lenda Marcellus",
    "legendary aegis": "Égide Lendária",
    "leon and lili": "Leon e Lili",
    "leon and lion": "Leon e o Leão",
    "leon the kitten": "Leon, o Gatinho",
    "leon's sigil cape": "Capa do Símbolo de Leon",
    "leopard": "Leopardo",
    "let butterfly dances": "Deixe as Borboletas Dançarem",
    "level ship": "Navio de Nível",
    "level-up sparks": "Faíscas de Level-up",
    "level-up spectacle": "Espetáculo de Level-up",
    "level-up spotlight": "Holofote de Level-up",
    "light castle": "Castelo de Luz",
    "like-pop": "Like-Pop",
    "lili the leopard": "Lili, a Leopardo",
    "little crown": "Coroa Pequena",
    "live pro badge": "Emblema LIVE Pro",
    "live ranking crown": "Coroa do Ranking LIVE",
    "live ranking headband": "Faixa do Ranking LIVE",
    "live ranking medal": "Medalha do Ranking LIVE",
    "live ranking party": "Festa do Ranking LIVE",
    "live ranking ticket": "Ingresso do Ranking LIVE",
    "lobo": "Lobo",
    "look up": "Olhe Para Cima",
    "lost in your music": "Perdido na Sua Música",
    "love call": "Chamada de Amor",
    "love drop": "Gota de Amor",
    "love flight": "Voo do Amor",
    "love glasses": "Óculos do Amor",
    "love in scent": "Amor no Perfume",
    "love painting": "Pintura de Amor",
    "love you": "Te Amo",
    "love you so much": "Te Amo Muito",
    "lover’s lock": "Tranca do Amor",
    "lucky airdrop box": "Caixa de Airdrop da Sorte",
    "lucky crown": "Coroa da Sorte",
    "lucky pony": "Pônei da Sorte",
    "luvx cheer": "Torcida LUVX",
    "magic accordion": "Acordeão Mágico",
    "magic genie": "Gênio Mágico",
    "magic potion": "Poção Mágica",
    "magic prop": "Adereço Mágico",
    "magic rhythm": "Ritmo Mágico",
    "magic world": "Mundo Mágico",
    "magnifying glass": "Lupa",
    "majestic hearts": "Corações Majestosos",
    "manifesting": "Manifestando",
    "mark of love": "Selo do Amor",
    "marked with love": "Marcado com Amor",
    "maro spider man": "Maro Spider-Man",
    "marvelous confetti": "Confete Marveloso",
    "masquerade": "Máscara",
    "matador": "Matador",
    "match maniac": "Maníaco da Partida",
    "match master": "Mestre da Partida",
    "matchtacular!": "Matchtacular!",
    "melodic birds": "Pássaros Melódicos",
    "melody glasses": "Óculos de Melodia",
    "melody headset": "Fone de Melodia",
    "meowsic trumpet": "Trompete Meowsic",
    "meteor shower": "Chuva de Meteoros",
    "metralhadora de dinheiro": "Metralhadora de Dinheiro",
    "mic champ": "Campeão do Microfone",
    "mind blown": "Mente Explodida",
    "mishka bear": "Urso Mishka",
    "mom's bonnet": "Chapeuzinho da Mamãe",
    "motorcycle": "Motocicleta",
    "music  album": "Álbum Musical",
    "music album": "Álbum Musical",
    "music bubbles": "Bolhas de Música",
    "music burst": "Explosão Musical",
    "music cloud": "Nuvem Musical",
    "music conductor": "Regente Musical",
    "music mate": "Amigo Musical",
    "music on stage": "Música no Palco",
    "my dream stage": "Meu Palco dos Sonhos",
    "my first rose": "Minha Primeira Rosa",
    "mystery box": "Caixa Misteriosa",
    "mystery firework": "Foguete Misterioso",
    "name shoutout": "Saudação do Nome",
    "naughty chicken": "Galinha Travessa",
    "neon rockstar": "Rockstar Neon",
    "obelisk argentina": "Obelisco Argentina",
    "óculos de sol": "Óculos de Sol",
    "office penguin": "Pinguim do Escritório",
    "oldies": "Oldies (Clássicos)",
    "out pops jollie!": "Sai o Jollie!",
    "over the cloud": "Por Cima da Nuvem",
    "overreact": "Reação Exagerada",
    "palm breeze": "Brisa de Palma",
    "panda snap": "Panda Snap",
    "papa capybara": "Papai Capivara",
    "paper crane": "Grifo de Papel",
    "paris": "Paris",
    "party blossom": "Flor da Festa",
    "party bus": "Ônibus da Festa",
    "party laser": "Laser de Festa",
    "party on&on": "Festa Sempre",
    "party pony": "Pônei da Festa",
    "paw call": "Chamado da Pata",
    "pearl chime": "Sininho de Pérola",
    "pegasus": "Pégaso",
    "penguin snowpal": "Pinguim da Neve",
    "penlight": "Luz de Caneta",
    "perfume": "Perfume",
    "pinata": "Piñata",
    "pinch face": "Apertando o Rosto",
    "pink cowboy": "Cowboy Rosa",
    "pink dream": "Sonho Rosa",
    "pirate's treasure": "Tesouro do Pirata",
    "play for you": "Toco Para Você",
    "poetry score": "Partitura Poética",
    "pony lantern": "Luminária do Pônei",
    "pop parrot": "Papagaio Pop",
    "potato to fries": "Batata a Fritas",
    "power chip": "Chip de Poder",
    "powerful mind": "Mente Poderosa",
    "prairie blitzy": "Blitzy da Campina",
    "prairie cooper": "Cooper da Campina",
    "prairie diny": "Diny da Campina",
    "prairie tom": "Tom da Campina",
    "premium shuttle": "Balsa Premium",
    "pretzel": "Pão Torcido",
    "private jet": "Jato Privado",
    "proof of the king": "Prova do Rei",
    "punch cuddle": "Abraço Soco",
    "puppy kisses": "Beijos de Filhote",
    "racing debut": "Estreia nas Corridas",
    "racing helmet": "Capacete de Corrida",
    "rain doll": "Boneca da Chuva",
    "rainbow slide": "Escorregador Arco-Íris",
    "raving snail": "Lesma em Festa",
    "raya gift card": "Cartão-Prenda Raya",
    "red devil corgi": "Corgi Diabólico",
    "red lightning": "Relâmpago Vermelho",
    "reindeer milk": "Leite de Rena",
    "relaxed goose": "Ganso Relaxado",
    "retro headset": "Fone Retrô",
    "retro melody": "Melodia Retrô",
    "rhythm bot": "Robô de Ritmo",
    "rhythm crown": "Coroa do Ritmo",
    "rhythmic bear": "Urso Rítmico",
    "ribbit ribbit": "Croac Croac",
    "rin the snowborn": "Rin, a Nascida da Neve",
    "ring of honor-cube": "Cubo do Ring of Honor",
    "rock and roll": "Rock and Roll",
    "rock cats": "Gatos do Rock",
    "rock idol": "Ídolo do Rock",
    "rock star": "Rock Star",
    "rocking shroom": "Cogumelo Balançante",
    "rocky the rock bean": "Rocky, o Feijão do Rock",
    "rocky's punch": "Soco do Rocky",
    "roo mother": "Mãe Canguru",
    "rookies cup": "Taça dos Novatos",
    "rosa": "Rosa",
    "rosa nebula": "Nebulosa Rosa",
    "rose bear": "Urso de Rosa",
    "rose hand": "Mão de Rosa",
    "rose soundwave": "Onda Sonora de Rosa",
    "rosie on stage": "Rosie no Palco",
    "rosie the rose bean": "Rosie, o Feijão de Rosa",
    "rosie's concert": "Concerto da Rosie",
    "rust reforged": "Rust Reforged",
    "rust vs world": "Rust vs World",
    "safari park": "Parque Safari",
    "sage the smart bean": "Sage, o Feijão Sabido",
    "sage's coinbot": "Coinbot do Sage",
    "sage's slash": "Corte do Sage",
    "sage’s venture": "Empreitada do Sage",
    "sakura-style dj": "DJ Estilo Sakura",
    "sam in new city": "Sam na Nova Cidade",
    "samfaring tom": "Tom Samfaring",
    "santa owl surprise": "Surpresa da Coruja Natalina",
    "sax appeal": "Atrativo de Sax",
    "sax groove": "Groove de Sax",
    "scroll": "Pergaminho",
    "sea blitzy": "Blitzy do Mar",
    "sea cooper": "Cooper do Mar",
    "sea diny": "Diny do Mar",
    "sea tom": "Tom do Mar",
    "seahorse pop": "Cavalo-Marinho Pop",
    "semsemia": "Semsemia",
    "shell of a warrior": "Concha de Guerreiro",
    "shine bright": "Brilhe Muito",
    "shiny air balloon": "Balão Brilhante",
    "shoot the apple": "Acerte a Maçã",
    "side by side": "Lado a Lado",
    "signature jet": "Jato Assinado",
    "sing in sync": "Canto em Sincronia",
    "sing together": "Canto Junto",
    "singing frog": "Sapo Cantor",
    "singing magic": "Magia Cantada",
    "singing mushroom": "Cogumelo Cantor",
    "singing sax": "Sax Cantor",
    "sky drift": "Deriva no Céu",
    "skyforge citadel": "Cidadela do Skyforge",
    "sloth peek": "Preguiça Espiando",
    "slow motion": "Câmera Lenta",
    "smile latte": "Latte de Sorriso",
    "sneaky jockey": "Joqueiro Esperto",
    "snow bloom": "Flor da Neve",
    "snowmoon parasol": "Guarda-Sol da Lua de Neve",
    "so cute": "Tão Fofo",
    "soccer ball": "Bola de Futebol",
    "soccer holo": "Futebol Holo",
    "songs of live": "Músicas do LIVE",
    "sound spell": "Feitiço Sonoro",
    "space love": "Amor Espacial",
    "sparkle dance": "Dança Cintilante",
    "sparkle pony": "Pônei Cintilante",
    "spartan helmet": "Elmo Espártaco",
    "spider web": "Teia de Aranha",
    "spider web 2.0": "Teia de Aranha 2.0",
    "spidey pin": "Pin do Spidey",
    "spin seal": "Selo Giratório",
    "spinning soccer": "Futebol Giratório",
    "spooky cat": "Gato Assustador",
    "spring bouquet": "Buquê da Primavera",
    "spring sprout": "Brotinho da Primavera",
    "squirrel": "Esquilo",
    "stadium": "Estádio",
    "stage of ring": "Palco do Ring",
    "stage of spiderman": "Palco do Spider-Man",
    "stage wiggle": "Balanço de Palco",
    "star goggles": "Óculos de Estrela",
    "star of red carpet": "Estrela do Tapete Vermelho",
    "star throne": "Trono da Estrela",
    "starry fluff": "Pelinho Estrelado",
    "starry seal": "Selo Estrelado",
    "storm blade": "Lâmina da Tempestade",
    "stormwave armor": "Armadura da Onda Tempestuosa",
    "strike a pose": "Faça uma Pose",
    "strong finish": "Finalização Forte",
    "style me up": "Me Estiliza",
    "sugar whiskers": "Bigodinhos de Açúcar",
    "suitcase": "Mala",
    "summoning horn": "Chifre de Invocação",
    "sundae bowl": "Tigela de Sundae",
    "sunny side up": "Ovo Do Lado do Sol",
    "sunset speedway": "Pista do Pôr do Sol",
    "super dad": "Super Pai",
    "super popular": "Super Popular",
    "superwoman": "Supermulher",
    "surfing penguin": "Pinguim Surfeiro",
    "surprise baby mob": "Turma de Bebezinhos Surpresa",
    "swan": "Cisne",
    "sweet flutter": "Voo Doce",
    "swing cello": "Cello Swing",
    "take the mic": "Pega o Microfone",
    "talking heartbeat": "Batimento Falante",
    "team bracelet": "Pulseira do Time",
    "tempo flute": "Flauta de Tempo",
    "the trial of sea": "O Julgamento do Mar",
    "thumbs up": "Da Paz",
    "thunder falcon": "Falcão do Trovão",
    "tidecaller trident": "Tridente do Chamador das Marés",
    "tiger lift": "Levantada do Tigre",
    "tiktok red carpet": "Tapete Vermelho do TikTok",
    "tiktok shuttle": "Balsa do TikTok",
    "tiktok stars": "Estrelas do TikTok",
    "tiktok universe": "Universo TikTok",
    "tiktok universe+": "Universo TikTok+",
    "time warp": "Distorção do Tempo",
    "tiny diny": "Diny Minúscula",
    "tom bear beret": "Boina do Tom Urso",
    "tom thunderfoot": "Tom Pés de Trovão",
    "tom's hug": "Abraço do Tom",
    "traffic cone": "Cone de Trânsito",
    "train": "Trem",
    "travel with you": "Viagem Com Você",
    "treasure clover": "Trevo do Tesouro",
    "treasure's key": "Chave do Tesouro",
    "treasured voice": "Voz Preciosa",
    "trending figure": "Figura em Alta",
    "tropical mask": "Máscara Tropical",
    "tundra blitzy": "Blitzy da Tundra",
    "tundra cooper": "Cooper da Tundra",
    "tundra diny": "Diny da Tundra",
    "tundra tom": "Tom da Tundra",
    "ukulele player": "Músico de Ukulelê",
    "ultimate fandom": "FANDOM Definitivo",
    "umbrella of love": "Guarda-Chuva do Amor",
    "under control": "Sob Controle",
    "undersea kingdom": "Reino Submarino",
    "unicorn fantasy": "Fantasia de Unicórnio",
    "united heart": "Coração Unido",
    "valerian's oath": "Juramento de Valerian",
    "valiant odyssey": "Odisseia Valente",
    "vespa tater": "Batata Vespa",
    "vibrant stage": "Palco Vibrante",
    "viking hammer": "Martelo Viking",
    "vintage flight": "Voo Vintage",
    "vinyl flip": "Revirando o Vinil",
    "vocal bear": "Urso Vocal",
    "vr goggles": "Óculos de RV",
    "w": "W",
    "wakey mallow": "Marshmallow Acordador",
    "warm cocoa": "Cacau Quentinho",
    "water buffalo": "Búfalo",
    "watermelon love": "Amor de Melancia",
    "wave firework": "Foguete em Onda",
    "wave lights": "Luzes em Onda",
    "welcome dallah": "Boas-Vindas Dallah",
    "whale diving": "Baleia Mergulhando",
    "white rose": "Rosa Branca",
    "wild mic": "Microfone Selvagem",
    "wind on kemenche": "Vento na Kemençe",
    "wink charm": "Encanto de Piscadela",
    "wink wink": "Pisca Pisca",
    "wishing cake": "Bolo dos Desejos",
    "work hard play harder": "Esforce Mais, Brinque Mais",
    "xmas tree hat": "Chapéu de Pinheirinho",
    "xxxl flowers": "Flores XXXL",
    "yellow lightning": "Relâmpago Amarelo",
    "you’re amazing": "Você É Incrível",
    "you're awesome": "Você É Massa",
    "you're so fly": "Você É Fantástico",
    "your concert": "Seu Concerto",
    "yuki's vigilance": "Vigilância da Yuki",
    "zeus": "Zeus"
};

// Traduz o nome de um presente para PT-BR usando o dicionário GIFT_TRANSLATIONS.
function translateGiftName(name) {
    if (typeof name !== 'string') return name;
    const trimmed = name.trim();
    if (!trimmed) return name;
    return GIFT_TRANSLATIONS[trimmed.toLowerCase()] || trimmed;
}

const usernameInput = document.getElementById('username');
const connectBtn = document.getElementById('connectBtn');
const disconnectBtn = document.getElementById('disconnectBtn');
const listenBtn = document.getElementById('listenBtn');
const statusDiv = document.getElementById('status');
const userTableBody = document.getElementById('userTableBody');
const allGiftsTableBody = document.getElementById('allGiftsTableBody');
const pinnedCommentsTableBody = document.getElementById('pinnedCommentsTableBody');
const correlationMessagesTableBody = document.getElementById('correlationMessagesTableBody');
const rankingTableBody = document.getElementById('rankingTableBody');
const targetExpirationMinutesInput = document.getElementById('targetExpirationMinutes');
const saveTargetExpirationBtn = document.getElementById('saveTargetExpirationBtn');
const targetGiftHistoryBtn = document.getElementById('targetGiftHistoryBtn');
const targetGiftsList = document.getElementById('targetGiftsList');
const availableGiftSelect = document.getElementById('availableGiftSelect');
const addTargetGiftBtn = document.getElementById('addTargetGiftBtn');
const targetGiftQuantity = document.getElementById('targetGiftQuantity');
const targetGiftTag = document.getElementById('targetGiftTag');
const pinnedCommentHistoryBtn = document.getElementById('pinnedCommentHistoryBtn');
const historyModalBackdrop = document.getElementById('historyModalBackdrop');
const historyModalTitle = document.getElementById('historyModalTitle');
const historyModalBody = document.getElementById('historyModalBody');
const historyModalCloseBtn = document.getElementById('historyModalCloseBtn');
const profileModalBackdrop = document.getElementById('profileModalBackdrop');
const profileModalBody = document.getElementById('profileModalBody');
const profileModalCloseBtn = document.getElementById('profileModalCloseBtn');
const deleteLiveModalBackdrop = document.getElementById('deleteLiveModalBackdrop');
const deleteLiveModalMessage = document.getElementById('deleteLiveModalMessage');
const deleteLiveModalCancelBtn = document.getElementById('deleteLiveModalCancelBtn');
const deleteLiveModalConfirmBtn = document.getElementById('deleteLiveModalConfirmBtn');
const deleteLiveModalCloseBtn = document.getElementById('deleteLiveModalCloseBtn');
let deleteLivePending = null;
const giftSearchInput = document.getElementById('giftSearchInput');
const allGiftsSection = document.getElementById('allGiftsSection');
const allGiftsTableContainer = document.getElementById('allGiftsTableContainer');

// --- New feature elements ---
const adminUsersSection = document.getElementById('adminUsersSection');
const adminUsersTableBody = document.getElementById('adminUsersTableBody');
const adminUsersRefreshBtn = document.getElementById('adminUsersRefreshBtn');
const createSubscriberBtn = document.getElementById('createSubscriberBtn');
const adminLivesSection = document.getElementById('adminLivesSection');
const authUserBar = document.getElementById('authUserBar');
const authUserEmail = document.getElementById('authUserEmail');
const adminPageBtn = document.getElementById('adminPageBtn');
const logoutBtn = document.getElementById('logoutBtn');

const adminLivesTableBody = document.getElementById('adminLivesTableBody');
const adminLivesRefreshBtn = document.getElementById('adminLivesRefreshBtn');
const adminLivesMoreBtn = document.getElementById('adminLivesMoreBtn');
let adminLivesLimit = 100;
const refreshRankingBtn = document.getElementById('refreshRankingBtn');
const rankingModeEngagementBtn = document.getElementById('rankingModeEngagementBtn');
const rankingModeTikTokBtn = document.getElementById('rankingModeTikTokBtn');
const rankingScoreTh = document.getElementById('rankingScoreTh');

// Modo do Ranking de Engajamento: "engagement" (score ponderado) ou
// "tiktok" (ranking in-room do TikTok: valor 💎 dos presentes). Persiste a preferência.
let rankingMode = (function () {
    try {
        return localStorage.getItem('tiktoklive.rankingMode') === 'tiktok' ? 'tiktok' : 'engagement';
    } catch (e) {
        return 'engagement';
    }
})();

let autoRemoveTimers = {};
let pinnedCommentTimers = {};
let flaggedMessageTimers = {};
let targetGiftHistory = [];
let pinnedCommentHistory = [];
let listenedMessages = [];
let listenedUserId = '';
let listenDraftValue = '';
let liveUsers = new Map();
let activeModalType = null;
let isAddingTargetGift = false;

const LIVE_USERS_MAX = 200;
let renderListenModalTimeout = null;

// Agenda a renderização do modal de escuta com debounce de 150ms para evitar re-render a cada mensagem.
function throttledRenderListenModal() {
    if (renderListenModalTimeout) {
        clearTimeout(renderListenModalTimeout);
    }
    renderListenModalTimeout = setTimeout(() => {
        renderListenModal({ preserveFocus: true });
        renderListenModalTimeout = null;
    }, 150);
}

// Normaliza um identificador de usuário (@, espaços, maiúsculas) para comparação.
function normalizeListenUser(value) {
    return String(value || '').trim().replace(/^@+/, '').toLowerCase();
}

// Converte valores heterogêneos de "segue/não segue" em true, false ou null.
function normalizeFollowerFlag(value) {
    if (value === true || value === 1 || value === '1' || value === 'true') {
        return true;
    }
    if (value === false || value === 0 || value === '0' || value === 'false') {
        return false;
    }
    return null;
}

// Combina o status de seguidor anterior com o novo, preservando true quando já confirmado.
function mergeFollowerStatus(previous, next) {
    const incoming = normalizeFollowerFlag(next);
    const current = normalizeFollowerFlag(previous);
    if (incoming === true) {
        return true;
    }
    if (incoming === false && current !== true) {
        return false;
    }
    if (current != null) {
        return current;
    }
    return incoming;
}

// Retorna o status de seguidor a exibir, priorizando o cache local de usuários da live.
function followerStatusForDisplay(data) {
    const key = normalizeListenUser((data && (data.uniqueId || data.nickname)) || '');
    const stored = key ? liveUsers.get(key) : null;
    if (stored && stored.isFollower != null) {
        return stored.isFollower;
    }
    return normalizeFollowerFlag(data && data.isFollower);
}

// Cria ou substitui o badge de seguidor de uma célula de usuário.
function ensureFollowerBadge(userTd, data) {
    if (!userTd) {
        return;
    }
    const badge = createFollowerBadge(followerStatusForDisplay(data));
    if (!badge) {
        return;
    }
    const existing = userTd.querySelector('.badge-follower, .badge-not-follower');
    if (existing) {
        existing.replaceWith(badge);
        return;
    }
    userTd.appendChild(badge);
}

// Guarda/atualiza um usuário visto na live no cache em memória (limite de 200).
function rememberLiveUser(data) {
    if (!data) {
        return;
    }

    const uniqueId = String(data.uniqueId || '').trim().replace(/^@+/, '');
    const nickname = String(data.nickname || uniqueId || '').trim();
    const key = normalizeListenUser(uniqueId || nickname);

    if (!key) {
        return;
    }

    const previous = liveUsers.get(key) || {};
    // Reinsere no fim do Map para manter ordem LRU em O(1).
    if (liveUsers.has(key)) {
        liveUsers.delete(key);
    }
    liveUsers.set(key, {
        uniqueId: uniqueId || previous.uniqueId || '',
        nickname: nickname || previous.nickname || uniqueId || 'Nao identificado',
        isFollower: mergeFollowerStatus(previous.isFollower, data.isFollower),
        lastSeen: Date.now()
    });

    // Limitar tamanho do Map em O(1) removendo os mais antigos.
    while (liveUsers.size > LIVE_USERS_MAX) {
        const oldestKey = liveUsers.keys().next().value;
        if (oldestKey === undefined) break;
        liveUsers.delete(oldestKey);
    }

    if (activeModalType === 'listen') {
        throttledRenderListenModal();
    }
}

// Filtra e ordena os usuários da live para o seletor de escuta (máx. 50).
function getLiveUserMatches(query) {
    const normalizedQuery = normalizeListenUser(query);
    return Array.from(liveUsers.values())
        .filter(user => {
            if (!normalizedQuery) {
                return true;
            }

            return normalizeListenUser(user.uniqueId).includes(normalizedQuery) ||
                normalizeListenUser(user.nickname).includes(normalizedQuery);
        })
        .sort((a, b) => (b.lastSeen || 0) - (a.lastSeen || 0))
        .slice(0, 50);
}

// Limita um array de histórico a 15 itens.
function trimHistory(items) {
    if (items.length > 15) {
        items.length = 15;
    }
}

// Adiciona uma mensagem de estado vazio ao elemento informado.
function appendEmptyState(parent) {
    const p = document.createElement('p');
    p.className = 'modal-empty';
    p.textContent = 'Nenhum registro ainda.';
    parent.appendChild(p);
}

// Cria a lista de itens de um modal, usando renderItem para cada linha.
function createModalList(items, renderItem) {
    const list = document.createElement('div');
    list.className = 'modal-list';

    if (!items.length) {
        appendEmptyState(list);
        return list;
    }

    items.forEach(item => {
        const row = document.createElement('div');
        row.className = 'modal-item';
        renderItem(row, item);
        list.appendChild(row);
    });

    return list;
}

// Renderiza nome, @handle e badge de seguidor em uma linha de modal.
function renderUserLine(row, nickname, uniqueId, isFollower) {
    const strong = document.createElement('strong');
    strong.className = 'user-name';
    const userText = nickname || uniqueId || 'Nao identificado';
    strong.textContent = uniqueId ? `${userText} (@${uniqueId})` : userText;
    if (uniqueId) {
        strong.classList.add('user-link');
        strong.title = 'Ver perfil';
        strong.addEventListener('click', () => openProfile(uniqueId));
    }
    row.appendChild(strong);

    const badge = createFollowerBadge(isFollower);
    if (badge) {
        row.appendChild(badge);
    }
}

// Cria o badge "Segue"/"Não Segue" conforme o status.
function createFollowerBadge(isFollower) {
    const flag = normalizeFollowerFlag(isFollower);
    if (flag === true) {
        const span = document.createElement('span');
        span.className = 'badge badge-follower';
        span.textContent = 'Segue';
        return span;
    }
    if (flag === false) {
        const span = document.createElement('span');
        span.className = 'badge badge-not-follower';
        span.textContent = 'Não Segue';
        return span;
    }
    return null;
}

// Formata uma data/hora no fuso de São Paulo (pt-BR).
function parseDateSafe(value) {
    if (value == null || value === '') {
        return null;
    }
    if (value instanceof Date) {
        return Number.isNaN(value.getTime()) ? null : value;
    }
    if (typeof value === 'number') {
        const d = new Date(value);
        return Number.isNaN(d.getTime()) ? null : d;
    }
    const raw = String(value).trim();
    if (!raw) return null;
    // Normaliza timestamps do Postgres ("2026-12-06 03:15:31+00" -> ISO com "T").
    const normalized = /^\d{4}-\d{2}-\d{2} \d{2}:\d{2}/.test(raw) ? raw.replace(' ', 'T') : raw;
    const d = new Date(normalized);
    return Number.isNaN(d.getTime()) ? null : d;
}

function saoPauloDateKey(date) {
    const parts = new Intl.DateTimeFormat('en-CA', {
        timeZone: 'America/Sao_Paulo',
        year: 'numeric',
        month: '2-digit',
        day: '2-digit'
    }).formatToParts(date);
    const map = Object.fromEntries(parts.map(p => [p.type, p.value]));
    return `${map.year}-${map.month}-${map.day}`;
}

// Formata datas de histórico de forma legível para humanos no fuso de São Paulo:
// "Hoje às 00:45:12", "Ontem às 23:10:05" ou "04/12/2026 às 21:30:00".
function formatSaoPauloDateTime(value) {
    const date = parseDateSafe(value);
    if (!date) {
        return '—';
    }
    const time = new Intl.DateTimeFormat('pt-BR', {
        timeZone: 'America/Sao_Paulo',
        hour: '2-digit',
        minute: '2-digit',
        second: '2-digit',
        hour12: false
    }).format(date);
    const now = new Date();
    const targetKey = saoPauloDateKey(date);
    if (targetKey === saoPauloDateKey(now)) {
        return `Hoje às ${time}`;
    }
    const yesterday = new Date(now.getTime() - 24 * 60 * 60 * 1000);
    if (targetKey === saoPauloDateKey(yesterday)) {
        return `Ontem às ${time}`;
    }
    const day = new Intl.DateTimeFormat('pt-BR', {
        timeZone: 'America/Sao_Paulo',
        day: '2-digit',
        month: '2-digit',
        year: 'numeric'
    }).format(date);
    return `${day} às ${time}`;
}

// Rótulo textual do status de resposta de um presente alvo.
function targetGiftResponseLabel(responseType) {
    if (responseType === 'manual') {
        return 'Respondido manualmente';
    }
    if (responseType === 'automatic') {
        return 'Respondido automaticamente';
    }
    return 'Pendente';
}

// Classe CSS correspondente ao status de resposta do presente alvo.
function targetGiftResponseClass(responseType) {
    if (responseType === 'manual' || responseType === 'automatic') {
        return responseType;
    }
    return 'pending';
}

// Registra no backend que um presente alvo foi respondido (manual/automático).
async function markTargetGiftAnswered(historyId, responseType) {
    const id = Number(historyId);
    if (!Number.isFinite(id) || id <= 0) {
        return;
    }
    try {
        await fetch('/api/target-gift-history/answer', {
            method: 'POST',
            headers: { 'Content-Type': 'application/json' },
            body: JSON.stringify({ id, responseType })
        });
    } catch (error) {
        console.error('[Frontend] Falha ao registrar resposta do presente alvo:', error);
    }
}

// Encontra a linha da fila pelo id do histórico de presente alvo.
function findTargetGiftRowByHistoryId(historyId) {
    const id = String(historyId);
    return Array.from(userTableBody.querySelectorAll('.user-row')).find(row => row.dataset.historyId === id) || null;
}

// Uma alteração por entrada; a ordem só muda após confirmação do servidor.
// Alterna o "fura fila" de uma entrada e reordena a fila local após confirmação do servidor.
async function markTargetGiftPriority(historyId, priority) {
    const id = Number(historyId);
    if (!Number.isFinite(id) || id <= 0) {
        return;
    }
    const row = findTargetGiftRowByHistoryId(id);
    if (!row || row.dataset.priorityPending === 'true') {
        return;
    }

    row.dataset.priorityPending = 'true';
    reorderGiftQueue();

    try {
        const response = await fetch('/api/target-gift-history/priority', {
            method: 'POST',
            headers: { 'Content-Type': 'application/json' },
            body: JSON.stringify({ id, priority })
        });
        if (!response.ok) {
            throw new Error(`status ${response.status}`);
        }
        const result = await response.json();
        row.dataset.priority = result.isPriority === true ? 'true' : 'false';
        if (result.priorityAt) {
            row.dataset.priorityAt = result.priorityAt;
        } else {
            delete row.dataset.priorityAt;
        }
    } catch (error) {
        console.error('[Frontend] Falha ao atualizar fura fila do presente alvo:', error);
        // A conexão pode cair após o commit. Reconsulta o estado persistido.
        await loadPendingTargetGifts();
    } finally {
        delete row.dataset.priorityPending;
        reorderGiftQueue();
    }
}

// Busca o histórico de presentes alvo na API.
async function loadTargetGiftHistoryFromApi() {
    try {
        const response = await fetch('/api/target-gift-history?limit=50');
        if (!response.ok) {
            throw new Error(`status ${response.status}`);
        }
        const items = await response.json();
        return Array.isArray(items) ? items : [];
    } catch (error) {
        console.error('[Frontend] Falha ao carregar histórico de presentes alvos:', error);
        return [];
    }
}

// Renderiza o modal com o histórico de presentes alvo.
async function renderGiftHistory() {
    historyModalTitle.textContent = 'Histórico de Presentes Alvos';
    historyModalBody.replaceChildren();

    const loading = document.createElement('p');
    loading.className = 'modal-empty';
    loading.textContent = 'Carregando histórico...';
    historyModalBody.appendChild(loading);

    const items = await loadTargetGiftHistoryFromApi();
    if (activeModalType !== 'target-gifts') {
        return;
    }

    historyModalBody.replaceChildren(createModalList(items, (row, item) => {
        renderUserLine(row, item.nickname, item.uniqueId, item.isFollower);

        const gift = document.createElement('span');
        gift.textContent = item.giftName || 'Presente Alvo';
        row.appendChild(gift);

        if (item.isPriority) {
            const priorityBadge = document.createElement('span');
            priorityBadge.className = 'priority-badge';
            priorityBadge.textContent = '⚡ Fura fila';
            row.appendChild(priorityBadge);
        }

        const meta = document.createElement('div');
        meta.className = 'modal-item-meta';

        const received = document.createElement('span');
        received.textContent = `Recebido: ${formatSaoPauloDateTime(item.receivedAt)}`;
        meta.appendChild(received);

        const answered = document.createElement('span');
        answered.textContent = item.answeredAt
            ? `Respondido: ${formatSaoPauloDateTime(item.answeredAt)}`
            : 'Respondido: Pendente';
        meta.appendChild(answered);
        row.appendChild(meta);

        const status = document.createElement('span');
        status.className = `modal-item-status ${targetGiftResponseClass(item.responseType)}`;
        status.textContent = targetGiftResponseLabel(item.responseType);
        row.appendChild(status);
    }));
}

// Renderiza o modal com o histórico de comentários fixados.
async function renderPinnedCommentHistory() {
    historyModalTitle.textContent = 'Histórico de Comentários Fixados';
    historyModalBody.replaceChildren();

    const loading = document.createElement('p');
    loading.className = 'modal-empty';
    loading.textContent = 'Carregando histórico...';
    historyModalBody.appendChild(loading);

    const items = await loadPinnedCommentsFromApi();
    if (activeModalType !== 'pinned-comments') {
        return;
    }

    historyModalBody.replaceChildren(createModalList(items, (row, item) => {
        renderUserLine(row, item.nickname, item.uniqueId, item.isFollower);

        const comment = document.createElement('span');
        comment.textContent = item.comment || '[sem texto identificado]';
        row.appendChild(comment);

        const meta = document.createElement('div');
        meta.className = 'modal-item-meta';
        const when = document.createElement('span');
        when.textContent = formatSaoPauloDateTime(item.timestamp);
        meta.appendChild(when);
        row.appendChild(meta);
    }));
}

// Renderiza o modal com o histórico de atendimentos PIX encerrados.
async function renderPixHistory() {
    historyModalTitle.textContent = 'Histórico PIX (WhatsApp)';
    historyModalBody.replaceChildren();

    const loading = document.createElement('p');
    loading.className = 'modal-empty';
    loading.textContent = 'Carregando histórico...';
    historyModalBody.appendChild(loading);

    let tickets = [];
    try {
        if (!window.TLMAuth) {
            throw new Error('sessão indisponível');
        }
        const response = await window.TLMAuth.authFetch('/api/pix/tickets?status=answered&limit=100');
        if (!response.ok) {
            throw new Error(`status ${response.status}`);
        }
        const data = await response.json();
        tickets = Array.isArray(data) ? data : [];
    } catch (error) {
        console.error('[Frontend] Falha ao carregar histórico PIX:', error);
    }
    if (activeModalType !== 'pix-history') {
        return;
    }

    const helpers = window.PixQueue || {};
    historyModalBody.replaceChildren(createModalList(tickets, (row, ticket) => {
        const label = typeof helpers.contactLabel === 'function'
            ? helpers.contactLabel(ticket.contact)
            : 'Atendimento';
        const name = document.createElement('strong');
        name.textContent = label;
        row.appendChild(name);

        if (ticket.hasReceipt) {
            const receipt = document.createElement('span');
            receipt.className = 'pix-badge';
            receipt.textContent = '📎';
            receipt.title = 'Tem comprovante';
            row.appendChild(receipt);
        }

        const subline = typeof helpers.contactSubline === 'function'
            ? helpers.contactSubline(ticket.contact)
            : '';
        if (subline) {
            const sub = document.createElement('div');
            sub.className = 'modal-item-meta';
            const phone = document.createElement('span');
            phone.textContent = subline;
            sub.appendChild(phone);
            row.appendChild(sub);
        }

        const meta = document.createElement('div');
        meta.className = 'modal-item-meta';

        if (ticket.paidTotalCents > 0 && typeof helpers.formatBRL === 'function') {
            const paid = document.createElement('span');
            paid.textContent = `Total: ${helpers.formatBRL(ticket.paidTotalCents)}`;
            meta.appendChild(paid);
        }

        const received = document.createElement('span');
        received.textContent = `Recebido: ${formatSaoPauloDateTime(ticket.receivedAt)}`;
        meta.appendChild(received);

        const answered = document.createElement('span');
        answered.textContent = ticket.answeredAt
            ? `Respondido: ${formatSaoPauloDateTime(ticket.answeredAt)}`
            : 'Respondido: Pendente';
        meta.appendChild(answered);
        row.appendChild(meta);

        const status = document.createElement('span');
        status.className = 'pix-chip pix-chip-done';
        status.textContent = 'Encerrado';
        row.appendChild(status);
    }));
}

// Define o usuário em escuta, limpando as mensagens se o usuário mudar.
function setListenedUser(value) {
    const nextUserId = normalizeListenUser(value);
    if (nextUserId !== listenedUserId) {
        listenedMessages = [];
    }
    listenedUserId = nextUserId;
}

// Renderiza o painel de sugestões de usuários vistos na live.
function renderLiveUserSelector(input) {
    const wrapper = document.createElement('div');
    wrapper.className = 'listen-user-panel';

    const users = getLiveUserMatches(input.value);
    if (!liveUsers.size) {
        const empty = document.createElement('p');
        empty.className = 'modal-empty';
        empty.textContent = 'Nenhum usuário visto na live ainda.';
        wrapper.appendChild(empty);
        return wrapper;
    }

    if (!users.length) {
        const empty = document.createElement('p');
        empty.className = 'modal-empty';
        empty.textContent = 'Nenhum usuário encontrado.';
        wrapper.appendChild(empty);
        return wrapper;
    }

    users.forEach(user => {
        const button = document.createElement('button');
        button.className = 'listen-user-option';
        button.type = 'button';

        const name = document.createElement('strong');
        name.textContent = user.nickname || user.uniqueId || 'Nao identificado';
        button.appendChild(name);

        const badge = createFollowerBadge(user.isFollower);
        if (badge) {
            button.appendChild(badge);
        }

        if (user.uniqueId) {
            const handle = document.createElement('span');
            handle.textContent = `@${user.uniqueId}`;
            button.appendChild(handle);
        }

        button.addEventListener('click', () => {
            listenDraftValue = user.uniqueId ? `@${user.uniqueId}` : user.nickname;
            setListenedUser(listenDraftValue);
            renderListenModal({ preserveFocus: true });
        });

        wrapper.appendChild(button);
    });

    return wrapper;
}

// Renderiza o modal de escuta (formulário, sugestões e mensagens).
function renderListenModal(options = {}) {
    historyModalTitle.textContent = 'Escuta';
    historyModalBody.replaceChildren();

    const form = document.createElement('form');
    form.className = 'listen-form';

    const input = document.createElement('input');
    input.type = 'text';
    input.placeholder = '@usuario';
    input.autocomplete = 'off';
    input.value = listenDraftValue;
    input.addEventListener('input', () => {
        listenDraftValue = input.value;
        throttledRenderListenModal();
    });

    const button = document.createElement('button');
    button.type = 'submit';
    button.textContent = 'Escutar';

    form.appendChild(input);
    form.appendChild(button);
    form.addEventListener('submit', event => {
        event.preventDefault();
        setListenedUser(input.value);
        listenDraftValue = listenedUserId ? `@${listenedUserId}` : '';
        renderListenModal();
    });

    historyModalBody.appendChild(form);
    historyModalBody.appendChild(renderLiveUserSelector(input));
    historyModalBody.appendChild(createModalList(listenedMessages, (row, item) => {
        renderUserLine(row, item.nickname, item.uniqueId, item.isFollower);
        const comment = document.createElement('span');
        comment.textContent = item.comment || '';
        row.appendChild(comment);
    }));

    if (options.preserveFocus) {
        input.focus();
        input.setSelectionRange(input.value.length, input.value.length);
    }
}

// Redesenha o modal ativo conforme o tipo.
function renderActiveModal() {
    if (activeModalType === 'target-gifts') {
        renderGiftHistory();
    } else if (activeModalType === 'pinned-comments') {
        renderPinnedCommentHistory();
    } else if (activeModalType === 'pix-history') {
        renderPixHistory();
    } else if (activeModalType === 'listen') {
        renderListenModal();
    }
}

// Abre o modal de histórico do tipo informado.
function openHistoryModal(type) {
    activeModalType = type;
    if (type === 'listen') {
        listenDraftValue = listenedUserId ? `@${listenedUserId}` : '';
    }
    renderActiveModal();
    historyModalBackdrop.classList.add('is-open');
    historyModalBackdrop.setAttribute('aria-hidden', 'false');
}

// Fecha o modal de perfil e limpa seu conteúdo.
function closeProfileModal() {
    if (!profileModalBackdrop) return;
    profileModalBackdrop.classList.remove('is-open');
    profileModalBackdrop.setAttribute('aria-hidden', 'true');
    profileModalBody.innerHTML = '';
}

// Fecha o modal de histórico e limpa o tipo ativo.
function closeHistoryModal() {
    historyModalBackdrop.classList.remove('is-open');
    historyModalBackdrop.setAttribute('aria-hidden', 'true');
    activeModalType = null;
}

// Busca e exibe o perfil de um usuário pelo uniqueId.
async function openProfile(uniqueId) {
    if (!profileModalBackdrop || !profileModalBody) return;
    profileModalBody.innerHTML = '<p style="color:var(--text-muted)">Carregando perfil...</p>';
    profileModalBackdrop.classList.add('is-open');
    profileModalBackdrop.setAttribute('aria-hidden', 'false');
    try {
        const response = await fetch('/api/profile?uid=' + encodeURIComponent(String(uniqueId)));
        const data = await response.json();
        renderProfile(data);
    } catch (error) {
        profileModalBody.innerHTML = '<p style="color:var(--pink)">Falha ao carregar o perfil do usuário.</p>';
        console.error('[Frontend] Falha ao carregar perfil:', error);
    }
}

// Monta o conteúdo do perfil (estatísticas, vidas, alertas e mensagens).
function renderProfile(profile) {
    if (!profileModalBody) return;
    profileModalBody.innerHTML = '';

    const header = document.createElement('div');
    header.style.marginBottom = '14px';
    header.innerHTML =
        '<div style="font-size:1.15em;font-weight:700;">' + escapeHtml(profile.nickname || profile.uniqueId || 'Participante') +
        ' <span style="color:var(--text-muted);font-weight:400;font-size:0.8em;">@' + escapeHtml(profile.uniqueId || '') + '</span></div>';
    const riskBadge = document.createElement('span');
    riskBadge.className = 'risk-badge ' + riskBadgeClass(profile.riskLevel);
    riskBadge.textContent = riskLabel(profile.riskLevel);
    header.appendChild(riskBadge);
    profileModalBody.appendChild(header);

    const stats = document.createElement('div');
    stats.className = 'report-summary';
    stats.style.marginBottom = '16px';
    const giftValue = profile.totalGiftUnits != null
        ? profile.totalGiftUnits
        : (profile.totalGifts != null ? profile.totalGifts : 0);
    const statItems = [
        { value: profile.totalMessages != null ? profile.totalMessages : 0, label: 'Mensagens' },
        { value: giftValue, label: 'Presentes' },
        { value: profile.totalGiftValue != null ? profile.totalGiftValue : 0, label: 'Valor 💎' },
        { value: profile.totalLikes != null ? profile.totalLikes : 0, label: 'Curtidas' },
        { value: profile.totalShares != null ? profile.totalShares : 0, label: 'Compartilhamentos' },
        { value: (profile.lastLives || []).length, label: 'Vidas participadas' }
    ];
    statItems.forEach(stat => {
        const box = document.createElement('div');
        box.className = 'report-stat';
        box.innerHTML = '<div class="stat-value">' + escapeHtml(String(stat.value)) + '</div><div class="stat-label">' + escapeHtml(stat.label) + '</div>';
        stats.appendChild(box);
    });
    profileModalBody.appendChild(stats);

    // Últimas vidas
    const lives = profile.lastLives || [];
    if (lives.length) {
        const h = document.createElement('h4');
        h.textContent = 'Últimas vidas';
        h.style.margin = '12px 0 6px';
        h.style.fontSize = '0.9em';
        h.style.color = 'var(--text-muted)';
        profileModalBody.appendChild(h);
        lives.forEach(live => {
            const row = document.createElement('div');
            row.className = 'suggestion-card';
            row.style.borderLeftColor = 'var(--pink)';
            row.innerHTML = '<div style="font-weight:600;">' + escapeHtml(live.liveName || 'Live') + '</div>' +
                '<div style="font-size:0.8em;color:var(--text-muted);">' +
                (live.messages != null ? escapeHtml(String(live.messages)) + ' mensagens, ' : '') +
                (live.gifts != null ? escapeHtml(String(live.gifts)) + ' presentes. ' : '') +
                ('Primeira: ' + escapeHtml(formatSaoPauloDateTime(live.firstSeen)) + ' • Última: ' + escapeHtml(formatSaoPauloDateTime(live.lastSeen))) +
                '</div>';
            profileModalBody.appendChild(row);
        });
    }

    // Alertas / infrações
    const alerts = profile.alerts || [];
    if (alerts.length) {
        const h2 = document.createElement('h4');
        h2.textContent = 'Alertas de moderação (' + alerts.length + ')';
        h2.style.margin = '12px 0 6px';
        h2.style.fontSize = '0.9em';
        h2.style.color = 'var(--text-muted)';
        profileModalBody.appendChild(h2);
        alerts.slice(0, 15).forEach(alert => {
            const row = document.createElement('div');
            row.className = 'suggestion-card';
            row.style.borderLeftColor = 'var(--pink)';
            row.innerHTML = '<div style="font-size:0.85em;">' + escapeHtml(alert.category || 'Infração') + '</div>' +
                '<div style="font-size:0.8em;color:var(--text-muted);">' + escapeHtml(alert.comment || '') + '</div>';
            profileModalBody.appendChild(row);
        });
    }

    // Últimas 10 mensagens
    const messages = profile.messages || [];
    if (messages.length) {
        const h3 = document.createElement('h4');
        h3.textContent = 'Últimas ' + Math.min(10, messages.length) + ' mensagens';
        h3.style.margin = '12px 0 6px';
        h3.style.fontSize = '0.9em';
        h3.style.color = 'var(--text-muted)';
        profileModalBody.appendChild(h3);
        messages.slice(0, 10).forEach(msg => {
            const row = document.createElement('div');
            row.className = 'suggestion-card';
            row.style.borderLeftColor = 'var(--cyan)';
            row.textContent = (msg.username || msg.uniqueId || '') + (msg.timestamp ? ' — ' + formatSaoPauloDateTime(msg.timestamp) : '') + ': ' + (msg.message || '');
            profileModalBody.appendChild(row);
        });
    }
}

// Atualiza o modal de presentes alvo quando um novo é recebido.
function addTargetGiftToHistory(user) {
    // Persistido no backend; o modal carrega de /api/target-gift-history.
    if (activeModalType === 'target-gifts') {
        renderGiftHistory();
    }
}

// Atualiza o modal de comentários fixados quando um novo chega.
function addPinnedCommentToHistory() {
    if (activeModalType === 'pinned-comments') {
        renderPinnedCommentHistory();
    }
}

// Adiciona ao histórico uma mensagem do usuário em escuta.
function handleListenedMessage(data) {
    if (!listenedUserId || !data) {
        return;
    }

    if (normalizeListenUser(data.uniqueId) !== listenedUserId) {
        return;
    }

    listenedMessages.unshift({
        uniqueId: data.uniqueId || '',
        nickname: data.nickname || data.uniqueId || 'Nao identificado',
        comment: data.comment || '',
        timestamp: data.timestamp || Date.now()
    });
    trimHistory(listenedMessages);
    if (activeModalType === 'listen') {
        throttledRenderListenModal();
    }
}

// Processa uma nova mensagem de chat recebida.
function handleNewChatMessage(data) {
    rememberLiveUser(data);
    handleListenedMessage(data);
}

// Limpa todos os históricos e o cache de usuários da live.
function clearHistories() {
    targetGiftHistory = [];
    pinnedCommentHistory = [];
    listenedMessages = [];
    listenedUserId = '';
    listenDraftValue = '';
    liveUsers.clear();
    renderActiveModal();
}

/** Rótulo curto para coluna Categoria (payload.category do servidor) */
function infractionCategoryLabel(category) {
    const map = {
        PROSELITISMO: 'Proselitismo Cristão',
        SPAM: 'Spam',
        GOLPE: 'Golpe',
        ODIO: 'Ataque Pessoal',
        OUTRO: 'Outro',
        REPETICAO: 'Repetição',
        CORRELACAO: 'Correlação Dino/Perfume'
    };
    const key = String(category || '').trim().toUpperCase();
    if (!key) return '—';
    return map[key] || key;
}

targetGiftHistoryBtn.addEventListener('click', () => openHistoryModal('target-gifts'));
pinnedCommentHistoryBtn.addEventListener('click', () => openHistoryModal('pinned-comments'));
listenBtn.addEventListener('click', () => openHistoryModal('listen'));

if (refreshRankingBtn) {
    refreshRankingBtn.addEventListener('click', () => loadRanking());
}

// Aplica e persiste o modo do ranking (engajamento ou TikTok) e recarrega.
function applyRankingMode(mode, reload = true) {
    rankingMode = mode === 'tiktok' ? 'tiktok' : 'engagement';
    try {
        localStorage.setItem('tiktoklive.rankingMode', rankingMode);
    } catch (e) { /* ignora: preferência só em memória */ }
    if (rankingModeEngagementBtn) {
        rankingModeEngagementBtn.classList.toggle('active', rankingMode !== 'tiktok');
    }
    if (rankingModeTikTokBtn) {
        rankingModeTikTokBtn.classList.toggle('active', rankingMode === 'tiktok');
    }
    if (reload) loadRanking();
}

// Sincroniza o botão ativo com o modo persistido (o carregamento inicial
// do ranking já acontece em loadInitialState/event stream).
applyRankingMode(rankingMode, false);

if (rankingModeEngagementBtn) {
    rankingModeEngagementBtn.addEventListener('click', () => applyRankingMode('engagement'));
}
if (rankingModeTikTokBtn) {
    rankingModeTikTokBtn.addEventListener('click', () => applyRankingMode('tiktok'));
}

// --- Sorteio de pergunta de seguidor ---
const questionDrawBtn = document.getElementById('questionDrawBtn');
const questionModalBackdrop = document.getElementById('questionModalBackdrop');
const questionModalBody = document.getElementById('questionModalBody');
const questionModalCloseBtn = document.getElementById('questionModalCloseBtn');
const questionModalCloseBottomBtn = document.getElementById('questionModalCloseBottomBtn');
const questionDrawAgainBtn = document.getElementById('questionDrawAgainBtn');

let questionDrawBusy = false;

function questionDrawQuery() {
    return sorteioLivePin ? '?live=' + encodeURIComponent(sorteioLivePin) : '';
}

function openQuestionModal() {
    if (!questionModalBackdrop) return;
    questionModalBackdrop.classList.add('is-open');
    questionModalBackdrop.setAttribute('aria-hidden', 'false');
}

function closeQuestionModal() {
    if (!questionModalBackdrop) return;
    questionModalBackdrop.classList.remove('is-open');
    questionModalBackdrop.setAttribute('aria-hidden', 'true');
}

function renderQuestionModal(question, errorMessage) {
    if (!questionModalBody) return;
    questionModalBody.replaceChildren();
    if (!question) {
        const empty = document.createElement('p');
        empty.className = 'question-modal-error';
        empty.textContent = errorMessage || 'Sem perguntas de seguidor disponíveis no momento. Aguarde a live gerar novas perguntas e tente de novo.';
        questionModalBody.appendChild(empty);
        return;
    }
    const nickname = document.createElement('div');
    nickname.className = 'question-modal-nickname';
    nickname.textContent = question.nickname || question.uniqueId || 'Seguidor';
    const text = document.createElement('div');
    text.className = 'question-modal-text';
    text.textContent = question.question;
    const meta = document.createElement('div');
    meta.className = 'question-modal-meta';
    const remaining = Number(question.total) || 0;
    meta.textContent = remaining > 0
        ? `${remaining} pergunta(s) de seguidor restante(s) nesta sessão`
        : 'Última pergunta de seguidor nesta sessão';
    questionModalBody.appendChild(nickname);
    questionModalBody.appendChild(text);
    questionModalBody.appendChild(meta);
}

async function drawQuestion() {
    if (questionDrawBusy) return;
    questionDrawBusy = true;
    if (questionDrawBtn) questionDrawBtn.disabled = true;
    if (questionDrawAgainBtn) questionDrawAgainBtn.disabled = true;
    try {
        const response = await fetch('/api/questions/random' + questionDrawQuery());
        const payload = await response.json().catch(() => ({}));
        if (response.ok) {
            renderQuestionModal(payload);
        } else {
            renderQuestionModal(null, payload.error);
        }
    } catch (error) {
        console.error('[Frontend] Falha ao sortear pergunta:', error);
        renderQuestionModal(null, 'Falha ao sortear pergunta. Verifique a conexão e tente de novo.');
    } finally {
        questionDrawBusy = false;
        if (questionDrawBtn) questionDrawBtn.disabled = false;
        if (questionDrawAgainBtn) questionDrawAgainBtn.disabled = false;
        openQuestionModal();
    }
}

if (questionDrawBtn) {
    questionDrawBtn.addEventListener('click', drawQuestion);
}
if (questionDrawAgainBtn) {
    questionDrawAgainBtn.addEventListener('click', drawQuestion);
}
if (questionModalCloseBtn) {
    questionModalCloseBtn.addEventListener('click', closeQuestionModal);
}
if (questionModalCloseBottomBtn) {
    questionModalCloseBottomBtn.addEventListener('click', closeQuestionModal);
}
if (questionModalBackdrop) {
    questionModalBackdrop.addEventListener('click', event => {
        if (event.target === questionModalBackdrop) {
            closeQuestionModal();
        }
    });
}
document.addEventListener('keydown', event => {
    if (event.key === 'Escape' && questionModalBackdrop && questionModalBackdrop.classList.contains('is-open')) {
        closeQuestionModal();
    }
});

historyModalCloseBtn.addEventListener('click', closeHistoryModal);
historyModalBackdrop.addEventListener('click', event => {
    if (event.target === historyModalBackdrop) {
        closeHistoryModal();
    }
});

if (profileModalCloseBtn) {
    profileModalCloseBtn.addEventListener('click', closeProfileModal);
}
if (profileModalBackdrop) {
    profileModalBackdrop.addEventListener('click', event => {
        if (event.target === profileModalBackdrop) {
            closeProfileModal();
        }
    });
}
document.addEventListener('keydown', event => {
    if (event.key === 'Escape' && activeModalType) {
        closeHistoryModal();
    }
});

{
    connectBtn.addEventListener('click', async () => {
        const username = usernameInput.value.trim().replace(/^@/, '');
        if (!username) {
            return;
        }

        setConnectingState();

        try {
            const response = await fetch('/api/connect', {
                method: 'POST',
                headers: {
                    'Content-Type': 'application/json'
                },
                body: JSON.stringify({ username })
            });

            if (!response.ok) {
                const payload = await response.json();
                throw new Error(payload.error || 'Falha ao conectar.');
            }
        } catch (error) {
            applyDisconnectedState(error.message);
        }
    });

    disconnectBtn.addEventListener('click', async () => {
        statusDiv.innerText = 'Desconectando...';

        try {
            await fetch('/api/disconnect', { method: 'POST' });
        } catch (error) {
            applyDisconnectedState(error.message);
        }
    });
}

const EXPIRATION_STORAGE_KEY = 'targetExpirationMinutes';

// Carrega o tempo de expiração padrão (0 = nunca expira). O valor oficial da
// organização vem de /api/settings via applyTargetExpirationFromSettings,
// evitando que um valor antigo do localStorage (ex.: 4 min) apague itens
// pendentes durante o boot antes da resposta do servidor.
function loadTargetExpirationMinutes() {
    if (!targetExpirationMinutesInput) {
        return;
    }
    targetExpirationMinutesInput.value = '0';
}

// Persiste no localStorage o tempo de expiração atual.
function persistTargetExpirationMinutes() {
    if (!targetExpirationMinutesInput) {
        return;
    }
    const minutes = getTargetExpirationMinutes();
    targetExpirationMinutesInput.value = String(minutes);
    try {
        localStorage.setItem(EXPIRATION_STORAGE_KEY, String(minutes));
    } catch {
        // ignore storage errors
    }
}

// Aplica o tempo de expiração vindo do servidor (/api/settings ou SSE settings-update).
function applyTargetExpirationFromSettings(settings) {
    if (!targetExpirationMinutesInput || !settings || typeof settings !== 'object') {
        return;
    }
    const raw = settings.targetExpirationMinutes;
    const minutes = Number.isFinite(Number(raw)) && Number(raw) >= 0 ? Math.floor(Number(raw)) : 0;
    const nextValue = String(minutes);
    const changed = targetExpirationMinutesInput.value !== nextValue;
    targetExpirationMinutesInput.value = nextValue;
    try {
        localStorage.setItem(EXPIRATION_STORAGE_KEY, nextValue);
    } catch {
        // ignore storage errors
    }
    if (changed) {
        resetTargetGiftTimers();
    }
}

// Persiste o tempo de expiração na organização (/api/settings) e no localStorage.
async function saveTargetExpirationMinutesToServer(minutes) {
    try {
        const res = await fetch('/api/settings');
        if (!res.ok) return false;
        const current = await res.json();
        const saveRes = await fetch('/api/settings', {
            method: 'POST',
            headers: { 'Content-Type': 'application/json' },
            body: JSON.stringify({ ...current, targetExpirationMinutes: minutes })
        });
        return saveRes.ok;
    } catch (e) {
        console.error('Erro ao salvar tempo de expiração:', e);
        return false;
    }
}

// Valida e aplica a mudança do tempo de expiração, sincronizando com a organização.
async function onExpirationMinutesChanged(shouldPersist) {
    const raw = String(targetExpirationMinutesInput?.value ?? '').trim();
    if (raw === '') {
        return;
    }
    const minutes = Number(raw);
    if (!Number.isFinite(minutes) || minutes < 0) {
        return;
    }
    const normalized = Math.floor(minutes);
    if (shouldPersist) {
        persistTargetExpirationMinutes();
        const ok = await saveTargetExpirationMinutesToServer(normalized);
        if (ok && saveTargetExpirationBtn) {
            const original = saveTargetExpirationBtn.textContent;
            saveTargetExpirationBtn.textContent = 'Salvo ✓';
            setTimeout(() => {
                if (saveTargetExpirationBtn.textContent === 'Salvo ✓') {
                    saveTargetExpirationBtn.textContent = original || 'Salvar';
                }
            }, 1500);
        }
    }
    resetTargetGiftTimers();
}

loadTargetExpirationMinutes();
if (targetExpirationMinutesInput) {
    // Aplica somente em 'change' (blur/Enter/setas) ou ao clicar em "Salvar",
    // nunca a cada tecla em 'input' para evitar apagar linhas no meio da digitação.
    targetExpirationMinutesInput.addEventListener('change', () => onExpirationMinutesChanged(true));
    targetExpirationMinutesInput.addEventListener('keydown', event => {
        if (event.key === 'Enter') {
            event.preventDefault();
            onExpirationMinutesChanged(true);
        }
    });
}
if (saveTargetExpirationBtn) {
    saveTargetExpirationBtn.addEventListener('click', () => onExpirationMinutesChanged(true));
}

// Atualiza o texto e a cor de estado do indicador de conexão.
function setStatus(text, state) {
    statusDiv.innerText = text;
    statusDiv.classList.remove('connected', 'connecting', 'reconnecting', 'error');
    if (state) {
        statusDiv.classList.add(state);
    }
}

// Coloca a interface no estado "conectando".
function setConnectingState() {
    connectBtn.disabled = true;
    disconnectBtn.disabled = true;
    setStatus('Conectando...', 'connecting');
}

// Coloca a interface no estado "conectado" com o nome do usuário.
function applyConnectedState(username) {
    setStatus(`Conectado a: ${username}`, 'connected');
    connectBtn.style.display = 'none';
    connectBtn.disabled = false;
    disconnectBtn.style.display = 'inline-block';
    disconnectBtn.disabled = false;
    usernameInput.disabled = true;
}

// Coloca a interface no estado desconectado/erro e limpa as tabelas.
function applyDisconnectedState(error) {
    sorteioLivePin = '';
    const isUserDisconnect = error === 'Desconectado pelo usuário' || error === 'Servidor encerrado';
    setStatus(isUserDisconnect ? 'Desconectado' : `Erro: ${error}`, isUserDisconnect ? '' : 'error');
    connectBtn.style.display = 'inline-block';
    connectBtn.disabled = false;
    disconnectBtn.style.display = 'none';
    disconnectBtn.disabled = false;
    usernameInput.disabled = false;
    clearTables();
    hideForecast();
}

// Limpa as tabelas, timers e históricos da interface.
function clearTables() {
    userTableBody.innerHTML = '';
    allGiftsTableBody.innerHTML = '';
    pinnedCommentsTableBody.innerHTML = '';
    if (correlationMessagesTableBody) {
        correlationMessagesTableBody.innerHTML = '';
    }

    for (const key in autoRemoveTimers) {
        clearTimeout(autoRemoveTimers[key]);
    }
    autoRemoveTimers = {};

    for (const key in pinnedCommentTimers) {
        clearTimeout(pinnedCommentTimers[key]);
    }
    pinnedCommentTimers = {};

    for (const key in flaggedMessageTimers) {
        clearTimeout(flaggedMessageTimers[key]);
    }
    flaggedMessageTimers = {};
    clearHistories();
}

// Trata eventos de status de conexão (conectado, reconectando ou erro).
function handleConnectionStatus(data) {
    console.log('[Frontend] handleConnectionStatus chamado:', data);
    if (data.success) {
        applyConnectedState(data.username);
        sorteioLivePin = String(data.username || '').trim();
        loadAvailableGifts();
        loadForecast();
        loadSorteio();
        loadEnquete();
        loadCorrelationModelStatus();
        console.log('[Frontend] handleConnectionStatus: restaurando históricos...');
        loadAllGifts();
        loadPendingTargetGifts();
        loadPinnedComments();
        return;
    }

    // Reconexão automática em andamento: mantém o estado atual visível
    // sem limpar as tabelas.
    if (data.retries) {
        applyReconnectingState(data.retries, data.nextRetryInMs);
        return;
    }

    applyDisconnectedState(data.error || 'Falha ao conectar.');
}

// Exibe o estado de reconexão automática mantendo as tabelas.
function applyReconnectingState(retries, nextRetryInMs) {
    const secs = Math.max(0, Math.round((nextRetryInMs || 0) / 1000));
    setStatus(`Reconectando (tentativa ${retries}, em ${secs}s)...`, 'reconnecting');
    // Mantém os botões no estado conectado; o usuário ainda pode parar.
    connectBtn.style.display = 'none';
    disconnectBtn.style.display = 'inline-block';
    disconnectBtn.disabled = false;
}

// Fila de presentes alvos (FIFO com "fura fila"): mesma ordenação da API
// (is_priority DESC, COALESCE(priority_at, received_at) ASC, received_at ASC, id ASC).
function giftQueueSortKey(row) {
    const priority = row.dataset.priority === 'true' ? 1 : 0;
    const receivedAt = Number(row.dataset.receivedAt || row.dataset.addedAt) || 0;
    let priorityAt = 0;
    if (row.dataset.priorityAt) {
        const parsed = new Date(row.dataset.priorityAt).getTime();
        priorityAt = Number.isFinite(parsed) ? parsed : receivedAt;
    }
    return {
        priority,
        coalesced: row.dataset.priorityAt ? priorityAt : receivedAt,
        receivedAt,
        historyId: Number(row.dataset.historyId) || 0
    };
}

// Compara duas linhas da fila de presentes seguindo a ordenação da API.
function compareGiftQueueRows(a, b) {
    const ka = giftQueueSortKey(a);
    const kb = giftQueueSortKey(b);
    if (ka.priority !== kb.priority) {
        return kb.priority - ka.priority;
    }
    if (ka.coalesced !== kb.coalesced) {
        return ka.coalesced - kb.coalesced;
    }
    if (ka.receivedAt !== kb.receivedAt) {
        return ka.receivedAt - kb.receivedAt;
    }
    return ka.historyId - kb.historyId;
}

// Tags livres por tipo de presente alvo (settings.targetGiftTags): exibidas na
// coluna "Fila" sem interferir nos badges "Fura fila" e "Próximo". `var` para
// que o harness de teste (vm) possa ler/atribuir via contexto.
var targetGiftTagsCache = {};

// Forma "compacta" de um nome de presente: sem acentos, minúsculas, só letras e dígitos.
function compactGiftName(value) {
    return String(value || '')
        .normalize('NFD')
        .replace(/[\u0300-\u036f]/g, '')
        .toLowerCase()
        .replace(/[^a-z0-9]/g, '');
}

function giftNameCandidates(value) {
    const raw = String(value || '').trim();
    if (!raw) return [];
    const list = [raw];
    if (typeof translateGiftName === 'function') {
        const translated = translateGiftName(raw);
        if (translated && translated !== raw) {
            list.push(translated);
        }
    }
    return list;
}

// Espelha matchesTargetGift do backend: normaliza acentos, considera tradução
// EN<->PT-BR e casa exatamente ou por substring compacta.
function giftMatchesTarget(name, target) {
    if (!target || !String(target).trim()) {
        return false;
    }
    const nameList = giftNameCandidates(name);
    const targetList = giftNameCandidates(target);
    for (const n of nameList) {
        const nCompact = compactGiftName(n);
        for (const t of targetList) {
            const tCompact = compactGiftName(t);
            if (tCompact !== '' && nCompact.includes(tCompact)) {
                return true;
            }
        }
    }
    return false;
}

// Devolve a tag do alvo que melhor casa com o nome do presente (exato antes de substring).
function targetGiftTagFor(giftName) {
    const targets = Object.keys(targetGiftTagsCache);
    const nameCompacts = giftNameCandidates(giftName).map(compactGiftName).filter(Boolean);
    for (const target of targets) {
        const targetCompacts = giftNameCandidates(target).map(compactGiftName).filter(Boolean);
        if (nameCompacts.some(nc => targetCompacts.includes(nc))) {
            return targetGiftTagsCache[target] || '';
        }
    }
    let bestTarget = '';
    let bestLen = 0;
    for (const target of targets) {
        if (giftMatchesTarget(giftName, target)) {
            const len = compactGiftName(target).length;
            if (!bestTarget || len > bestLen) {
                bestTarget = target;
                bestLen = len;
            }
        }
    }
    return bestTarget ? (targetGiftTagsCache[bestTarget] || '') : '';
}

// Reconstrói as tags "Fura fila" e "Próximo" conforme o estado da fila.
function updateQueueCell(row) {
    const cell = row.querySelector('.queue-cell');
    if (!cell) {
        return;
    }

    cell.querySelectorAll('.priority-badge, .queue-head-chip, .queue-tag-badge').forEach(el => el.remove());

    if (row.dataset.priority === 'true') {
        const badge = document.createElement('span');
        badge.className = 'priority-badge';
        badge.textContent = '⚡ Fura fila';
        cell.appendChild(badge);
    }

    if (row.classList.contains('queue-head')) {
        const chip = document.createElement('span');
        chip.className = 'queue-head-chip';
        chip.textContent = 'Próximo';
        cell.appendChild(chip);
    }

    const giftCell = row.querySelector('.gift-name-cell');
    const rawGiftName = row.dataset.giftName || (giftCell ? giftCell.innerText : '');
    const tag = rawGiftName ? targetGiftTagFor(rawGiftName) : '';
    if (tag) {
        const tagBadge = document.createElement('span');
        tagBadge.className = 'queue-tag-badge';
        tagBadge.textContent = `🏷 ${tag}`;
        cell.appendChild(tagBadge);
    }
}

// Ordena todos os .user-row da fila e re-aplica na tabela; destaca a primeira
// linha ("próximo a responder") com a classe queue-head.
function reorderGiftQueue() {
    const rows = Array.from(userTableBody.querySelectorAll('.user-row'));
    if (!rows.length) {
        return;
    }
    rows.sort(compareGiftQueueRows);
    rows.forEach(row => userTableBody.appendChild(row));
    rows.forEach((row, index) => {
        row.classList.toggle('queue-head', index === 0);
    });
    rows.forEach(updateQueueCell);
}

// Adiciona ou atualiza um presente alvo na fila exibida na tabela.
function addUserToList(user, options = {}) {
    rememberLiveUser(user);
    if (!options.fromHistory) {
        addTargetGiftToHistory(user);
    }

    const historyId = user.historyId != null ? String(user.historyId) : '';

    if (historyId) {
        const existingByHistory = Array.from(userTableBody.querySelectorAll('.user-row')).find(row => {
            return row.dataset.historyId === historyId;
        });
        if (existingByHistory) {
            // Restauração: o banco é a fonte de verdade — re-sincroniza os
            // flags da fila (ex.: POST persistiu no servidor mas o cliente
            // tratou como falha e reverteu localmente).
            if (options.fromHistory) {
                existingByHistory.dataset.priority = user.isPriority === true ? 'true' : 'false';
                if (user.priorityAt) {
                    existingByHistory.dataset.priorityAt = String(user.priorityAt);
                } else {
                    delete existingByHistory.dataset.priorityAt;
                }
            }
            applyTargetGiftReceivedAt(existingByHistory, user.receivedAt, options.fromHistory);
            startAutoRemoveTimer(user.uniqueId, user.giftName, existingByHistory, {
                refreshStart: !options.fromHistory
            });
            reorderGiftQueue();
            return;
        }
    }

    const existingRow = !historyId && Array.from(userTableBody.querySelectorAll('.user-row')).find(row => {
        const rowGift = row.dataset.giftName || row.querySelector('.gift-name-cell').innerText;
        return !row.dataset.historyId &&
            String(row.getAttribute('data-id')).toLowerCase() === String(user.uniqueId).toLowerCase() &&
            rowGift === user.giftName;
    });

    if (existingRow) {
        if (!options.fromHistory) {
            const previousHistoryId = existingRow.dataset.historyId;
            if (previousHistoryId && previousHistoryId !== historyId) {
                markTargetGiftAnswered(previousHistoryId, 'automatic');
            }
        }
        if (historyId) {
            existingRow.dataset.historyId = historyId;
        }
        // Mantém o merge atual; sincroniza o estado da fila com a entrada
        // (fura fila por tipo chega com isPriority no evento SSE; sem
        // priorityAt, a ordenação usa received_at, que é o priority_at no banco).
        existingRow.dataset.priority = user.isPriority === true ? 'true' : 'false';
        if (user.priorityAt) {
            existingRow.dataset.priorityAt = String(user.priorityAt);
        } else {
            delete existingRow.dataset.priorityAt;
        }
        if (user.isRed) {
            existingRow.classList.add('red');
        }
        applyTargetGiftReceivedAt(existingRow, user.receivedAt, options.fromHistory);
        startAutoRemoveTimer(user.uniqueId, user.giftName, existingRow, {
            refreshStart: !options.fromHistory
        });
        reorderGiftQueue();
        return;
    }

    const tr = document.createElement('tr');
    tr.className = 'user-row';
    tr.setAttribute('data-id', user.uniqueId);
    tr.dataset.giftName = String(user.giftName || '');
    if (historyId) {
        tr.dataset.historyId = historyId;
    }
    if (user.isPriority === true) {
        tr.dataset.priority = 'true';
    }
    if (user.priorityAt) {
        tr.dataset.priorityAt = String(user.priorityAt);
    }

    if (user.isRed) {
        tr.classList.add('red');
    }

    const userTd = document.createElement('td');
    userTd.setAttribute('data-label', 'Usuário');
    // Nome e indicador de seguidor empilhados (badge abaixo do nome). Quando o
    // evento do presente não informa o status (flag nula), assume "Não Segue":
    // toda linha da fila de alvos precisa indicar o estado.
    const userCellStack = document.createElement('div');
    userCellStack.className = 'user-cell-stack';
    const userSpan = document.createElement('span');
    userSpan.className = 'user-name';
    userSpan.textContent = user.nickname;
    if (user.uniqueId) {
        userSpan.style.cursor = 'pointer';
        userSpan.title = 'Ver perfil';
        userSpan.addEventListener('click', () => openProfile(user.uniqueId));
    }
    userCellStack.appendChild(userSpan);

    const followFlag = followerStatusForDisplay(user);
    const badge = createFollowerBadge(followFlag == null ? false : followFlag);
    if (badge) {
        userCellStack.appendChild(badge);
    }
    userTd.appendChild(userCellStack);

    tr.appendChild(userTd);

    const giftTd = document.createElement('td');
    giftTd.setAttribute('data-label', 'Presente');
    giftTd.className = 'gift-name-cell';
    giftTd.textContent = user.giftName;
    tr.appendChild(giftTd);

    const queueTd = document.createElement('td');
    queueTd.setAttribute('data-label', 'Fila');
    queueTd.className = 'queue-cell';
    tr.appendChild(queueTd);

    const actionTd = document.createElement('td');
    actionTd.setAttribute('data-label', 'Ação');
    const actionBtn = document.createElement('button');
    actionBtn.className = 'action-btn';
    actionBtn.dataset.uniqueId = user.uniqueId;
    actionBtn.dataset.giftName = user.giftName;
    actionBtn.textContent = 'Respondido';
    actionBtn.addEventListener('click', event => {
        removeUser(event.currentTarget.dataset.uniqueId, event.currentTarget.dataset.giftName, event.currentTarget);
    });
    actionTd.appendChild(actionBtn);
    tr.appendChild(actionTd);

    applyTargetGiftReceivedAt(tr, user.receivedAt, options.fromHistory);
    userTableBody.appendChild(tr);
    startAutoRemoveTimer(user.uniqueId, user.giftName, tr, {
        refreshStart: !options.fromHistory
    });
    reorderGiftQueue();
}

// Grava o horário de recebimento do presente nos data-attributes da linha.
function applyTargetGiftReceivedAt(element, receivedAt, fromHistory) {
    if (!receivedAt) {
        return;
    }
    const ts = new Date(receivedAt).getTime();
    if (Number.isFinite(ts)) {
        element.dataset.receivedAt = String(ts);
        if (fromHistory && !element.dataset.addedAt) {
            element.dataset.addedAt = String(ts);
        }
    }
}

// Agenda a remoção automática de um presente alvo ao expirar o prazo.
function startAutoRemoveTimer(uniqueId, giftName, element, options = {}) {
    const refreshStart = options.refreshStart !== false;
    const timerKey = element.dataset.historyId ? `history:${element.dataset.historyId}` : `${uniqueId}-${giftName}`;

    if (autoRemoveTimers[timerKey]) {
        clearTimeout(autoRemoveTimers[timerKey]);
        delete autoRemoveTimers[timerKey];
    }

    if (refreshStart || !element.dataset.addedAt) {
        element.dataset.addedAt = String(Date.now());
    }

    // 0 desativa a expiração automática: a linha só sai quando o operador clicar em "Respondido".
    const expirationMs = getTargetExpirationMs();
    if (!Number.isFinite(expirationMs) || expirationMs <= 0) {
        return;
    }

    const addedAt = Number(element.dataset.addedAt) || Date.now();
    const remainingMs = expirationMs - (Date.now() - addedAt);

    if (remainingMs <= 0) {
        markTargetGiftAnswered(element.dataset.historyId, 'automatic');
        element.remove();
        reorderGiftQueue();
        if (activeModalType === 'target-gifts') {
            renderGiftHistory();
        }
        return;
    }

    // Navegadores usam inteiro 32-bit assinado em setTimeout (máx. ~24,8 dias):
    // acima disso o delay estoura para 1ms e remove a linha imediatamente.
    const MAX_TIMEOUT_MS = 2147483647;
    if (remainingMs > MAX_TIMEOUT_MS) {
        autoRemoveTimers[timerKey] = setTimeout(() => {
            startAutoRemoveTimer(uniqueId, giftName, element, { refreshStart: false });
        }, MAX_TIMEOUT_MS);
        return;
    }

    autoRemoveTimers[timerKey] = setTimeout(() => {
        markTargetGiftAnswered(element.dataset.historyId, 'automatic');
        element.remove();
        delete autoRemoveTimers[timerKey];
        reorderGiftQueue();
        if (activeModalType === 'target-gifts') {
            renderGiftHistory();
        }
    }, remainingMs);
}

// Retorna o tempo de expiração configurado em minutos (padrão 0 = não expira).
function getTargetExpirationMinutes() {
    const raw = String(targetExpirationMinutesInput?.value ?? '').trim();
    if (raw === '') {
        return 0;
    }
    const minutes = Number(raw);
    return Number.isFinite(minutes) && minutes >= 0 ? Math.floor(minutes) : 0;
}

// Retorna o tempo de expiração em milissegundos.
function getTargetExpirationMs() {
    return getTargetExpirationMinutes() * 60 * 1000;
}

// Reprograma os timers de todos os presentes alvo com o prazo atual.
function resetTargetGiftTimers() {
    Array.from(userTableBody.querySelectorAll('.user-row')).forEach(row => {
        const uniqueId = row.getAttribute('data-id');
        const giftName = row.dataset.giftName || row.querySelector('.gift-name-cell')?.innerText;
        if (uniqueId && giftName) {
            // Mantém o horário original do presente e só reaplica o prazo atual.
            startAutoRemoveTimer(uniqueId, giftName, row, { refreshStart: false });
        }
    });
}

// Normaliza o id de usuário para comparação na tabela de presentes.
function normalizeUserIdForGift(uniqueId) {
    return String(uniqueId || '').toLowerCase();
}

// Lê e normaliza o nome do presente de uma linha da tabela.
function normalizedGiftNameInTable(row) {
    return (row.querySelector('.gift-name-cell')?.innerText || '').trim().toLowerCase();
}

// Normaliza o nome do presente vindo do payload.
function normalizedGiftNameFromPayload(gift) {
    return String(gift.giftName || '').trim().toLowerCase();
}

// Localiza na tabela "todos os presentes" a linha de um presente (por id ou nome).
function findAllGiftsRowForGift(gift) {
    const uid = normalizeUserIdForGift(gift.uniqueId);
    const giftId = gift.giftId != null && gift.giftId !== '' ? String(gift.giftId) : '';
    const name = normalizedGiftNameFromPayload(gift);
    return Array.from(allGiftsTableBody.querySelectorAll('tr')).find(row => {
        if (normalizeUserIdForGift(row.getAttribute('data-user-id')) !== uid) {
            return false;
        }
        const rowGiftId = row.getAttribute('data-gift-id') || '';
        if (giftId && rowGiftId) {
            return rowGiftId === giftId;
        }
        return normalizedGiftNameInTable(row) === name;
    });
}

// Lê a quantidade exibida na célula de contagem de uma linha.
function getGiftCountFromTableRow(row) {
    const cell = row.querySelector('.gift-count-cell');
    if (!cell) {
        return 0;
    }
    const n = parseInt(String(cell.textContent).trim(), 10);
    return Number.isFinite(n) && n >= 0 ? n : 0;
}

// Indica se um combo de presentes ainda está em andamento.
function isGiftStreakInProgress(gift) {
    const v = gift ? gift.repeatEnd : undefined;
    return v === false || v === 0 || v === 'false' || v === '0';
}

// Lê a quantidade já confirmada (sem o combo em andamento) de uma linha.
function committedGiftCountFromRow(row) {
    const raw = row.getAttribute('data-committed');
    if (raw == null || raw === '') {
        return getGiftCountFromTableRow(row);
    }
    const n = Number(raw);
    return Number.isFinite(n) && n >= 0 ? n : 0;
}

// Reordena a tabela de presentes pela quantidade (decrescente) somente se a ordem mudou.
function reorderAllGiftsTableByCount() {
    const rows = Array.from(allGiftsTableBody.children);
    let alreadySorted = true;
    for (let i = 1; i < rows.length; i++) {
        const prev = Number(rows[i - 1].getAttribute('data-count')) || 0;
        const curr = Number(rows[i].getAttribute('data-count')) || 0;
        if (curr > prev) {
            alreadySorted = false;
            break;
        }
    }
    if (alreadySorted) {
        return;
    }
    rows.sort((a, b) => (Number(b.getAttribute('data-count')) || 0) - (Number(a.getAttribute('data-count')) || 0));
    const frag = document.createDocumentFragment();
    rows.forEach(row => frag.appendChild(row));
    allGiftsTableBody.appendChild(frag);
}

let allGiftsRefreshTimer = null;
function scheduleAllGiftsRefresh() {
    if (allGiftsRefreshTimer !== null) {
        return;
    }
    allGiftsRefreshTimer = setTimeout(() => {
        allGiftsRefreshTimer = null;
        reorderAllGiftsTableByCount();
        trimAllGiftsTable(200);
    }, 150);
}

// Limita o número de linhas da tabela de presentes.
function trimAllGiftsTable(maxRows) {
    while (allGiftsTableBody.children.length > maxRows) {
        allGiftsTableBody.lastElementChild.remove();
    }
}

// Filtra as linhas da tabela de presentes pelo texto buscado.
function applyGiftFilter() {
    if (!giftSearchInput) return;
    const filterText = giftSearchInput.value.trim().toLowerCase();
    const rows = Array.from(allGiftsTableBody.querySelectorAll('tr'));
    
    rows.forEach(row => {
        const giftName = (row.getAttribute('data-gift-name') || '').toLowerCase();
        if (!filterText || giftName.includes(filterText)) {
            row.style.display = '';
        } else {
            row.style.display = 'none';
        }
    });
}

if (giftSearchInput) {
    giftSearchInput.addEventListener('input', applyGiftFilter);
}

// Adiciona/incrementa um presente recebido na tabela "todos os presentes".
function addAllGiftToList(gift) {
    rememberLiveUser(gift);

    const quantity = Math.max(1, Number(gift.repeatCount) || 1);
    const inProgress = isGiftStreakInProgress(gift);
    const existingRow = findAllGiftsRowForGift(gift);

    if (existingRow) {
        const committed = committedGiftCountFromRow(existingRow);
        // Combo em andamento: mostra committed + repeatCount. No fim, soma só o combo (não o total já exibido).
        const nextCommitted = inProgress ? committed : committed + quantity;
        const nextPending = inProgress ? quantity : 0;
        const next = nextCommitted + nextPending;
        existingRow.setAttribute('data-committed', String(nextCommitted));
        existingRow.setAttribute('data-count', String(next));
        const countCell = existingRow.querySelector('.gift-count-cell');
        if (countCell) {
            countCell.textContent = String(next);
        }
        if (gift.isRed) {
            existingRow.classList.add('red');
        }
        ensureFollowerBadge(existingRow.querySelector('td'), gift);
        scheduleAllGiftsRefresh();
        return;
    }

    const committed = inProgress ? 0 : quantity;
    const pending = inProgress ? quantity : 0;
    const total = committed + pending;

    const tr = document.createElement('tr');
    tr.className = 'gift-row';
    tr.setAttribute('data-id', gift.uniqueId);
    tr.setAttribute('data-user-id', gift.uniqueId);
    tr.setAttribute('data-gift-id', gift.giftId != null && gift.giftId !== '' ? String(gift.giftId) : '');
    tr.setAttribute('data-gift-name', gift.giftName || '');
    tr.setAttribute('data-committed', String(committed));
    tr.setAttribute('data-count', String(total));
    tr.setAttribute('data-target-gift', gift.isTargetGift ? 'true' : 'false');

    if (gift.isRed) {
        tr.classList.add('red');
    }

    const userTd = document.createElement('td');
    userTd.setAttribute('data-label', 'Usuário');
    const userSpan = document.createElement('span');
    userSpan.className = 'user-name';
    userSpan.textContent = gift.nickname;
    if (gift.uniqueId) {
        userSpan.style.cursor = 'pointer';
        userSpan.title = 'Ver perfil';
        userSpan.addEventListener('click', () => openProfile(gift.uniqueId));
    }
    userTd.appendChild(userSpan);

    const badge = createFollowerBadge(followerStatusForDisplay(gift));
    if (badge) {
        userTd.appendChild(badge);
    }
    tr.appendChild(userTd);

    const giftTd = document.createElement('td');
    giftTd.setAttribute('data-label', 'Presente');
    giftTd.className = 'gift-name-cell';
    giftTd.textContent = gift.giftName;
    tr.appendChild(giftTd);

    const countTd = document.createElement('td');
    countTd.setAttribute('data-label', 'Qtd');
    countTd.className = 'gift-count-cell';
    countTd.textContent = String(total);
    tr.appendChild(countTd);

    if (giftSearchInput) {
        const filterText = giftSearchInput.value.trim().toLowerCase();
        if (filterText && !(gift.giftName || '').toLowerCase().includes(filterText)) {
            tr.style.display = 'none';
        }
    }
    allGiftsTableBody.appendChild(tr);
    scheduleAllGiftsRefresh();
}

// Gera uma chave única para identificar um comentário fixado.
function pinnedCommentKey(pinnedComment) {
    if (pinnedComment.pinId) {
        return `pin:${pinnedComment.pinId}`;
    }
    if (pinnedComment.id) {
        return `id:${pinnedComment.id}`;
    }
    return `${String(pinnedComment.uniqueId || '').toLowerCase()}|${pinnedComment.comment || ''}|${pinnedComment.timestamp || ''}`;
}

// Adiciona um comentário fixado à tabela com remoção automática.
function addPinnedCommentToList(pinnedComment, options = {}) {
    rememberLiveUser(pinnedComment);
    if (!options.fromHistory) {
        addPinnedCommentToHistory();
    }

    const key = pinnedCommentKey(pinnedComment);
    const existing = Array.from(pinnedCommentsTableBody.querySelectorAll('.pinned-comment-row')).find(row => {
        return row.dataset.pinKey === key;
    });
    if (existing) {
        return;
    }

    const timerKey = `${pinnedComment.pinId || pinnedComment.timestamp || Date.now()}-${Math.random()}`;
    const tr = document.createElement('tr');
    tr.className = 'pinned-comment-row';
    tr.setAttribute('data-id', pinnedComment.uniqueId || '');
    tr.dataset.pinKey = key;

    const userTd = document.createElement('td');
    userTd.setAttribute('data-label', 'Usuário');
    const userSpan = document.createElement('span');
    userSpan.className = 'user-name';
    userSpan.innerText = pinnedComment.nickname || pinnedComment.uniqueId || 'Nao identificado';
    if (pinnedComment.uniqueId) {
        userSpan.style.cursor = 'pointer';
        userSpan.title = 'Ver perfil';
        userSpan.addEventListener('click', () => openProfile(pinnedComment.uniqueId));
    }
    userTd.appendChild(userSpan);

    const badge = createFollowerBadge(followerStatusForDisplay(pinnedComment));
    if (badge) {
        userTd.appendChild(badge);
    }

    const commentTd = document.createElement('td');
    commentTd.setAttribute('data-label', 'Comentário');
    commentTd.className = 'comment-cell';
    commentTd.innerText = pinnedComment.comment || '[sem texto identificado]';

    tr.appendChild(userTd);
    tr.appendChild(commentTd);
    pinnedCommentsTableBody.prepend(tr);

    if (!options.fromHistory) {
        pinnedCommentTimers[timerKey] = setTimeout(() => {
            tr.remove();
            delete pinnedCommentTimers[timerKey];
        }, 50 * 1000);
    }

    if (pinnedCommentsTableBody.children.length > 50) {
        pinnedCommentsTableBody.lastChild.remove();
    }
}

// Adiciona uma mensagem sinalizada (infração) à tabela de alertas.
function addFlaggedMessageToList(data) {
    if (!correlationMessagesTableBody) {
        return;
    }

    rememberLiveUser(data);

    const category = String(data.category || '').toUpperCase();
    if (!['REPETICAO', 'CORRELACAO', 'SPAM', 'GOLPE', 'PROSELITISMO', 'ODIO', 'OUTRO'].includes(category)) {
        return;
    }

    const messageKey = `alert-${category}-${String(data.uniqueId || '').toLowerCase()}-${String(data.comment || '').toLowerCase()}`;
    const existingRow = Array.from(correlationMessagesTableBody.children).find(row => row.dataset.messageKey === messageKey);
    if (existingRow) {
        existingRow.classList.add('blink-row');
        setTimeout(() => existingRow.classList.remove('blink-row'), 2000);
        return;
    }

    const timerKey = `flagged-${Date.now()}-${Math.random()}`;
    const tr = document.createElement('tr');
    tr.className = 'flagged-message-row blink-row';
    tr.dataset.messageKey = messageKey;

    const tdUser = document.createElement('td');
    tdUser.setAttribute('data-label', 'Usuário');
    const spanUser = document.createElement('span');
    spanUser.className = 'user-name';
    spanUser.textContent = data.nickname != null ? String(data.nickname) : '';
    if (data.uniqueId) {
        spanUser.style.cursor = 'pointer';
        spanUser.title = 'Ver perfil';
        spanUser.addEventListener('click', () => openProfile(data.uniqueId));
    }
    tdUser.appendChild(spanUser);

    const badge = createFollowerBadge(followerStatusForDisplay(data));
    if (badge) {
        tdUser.appendChild(badge);
    }

    const tdMsg = document.createElement('td');
    tdMsg.setAttribute('data-label', 'Mensagem');
    tdMsg.className = 'comment-cell';
    tdMsg.textContent = data.comment != null ? String(data.comment) : '';

    const tdCat = document.createElement('td');
    tdCat.setAttribute('data-label', 'Tipo');
    const spanCat = document.createElement('span');
    spanCat.className = 'infraction-category';
    spanCat.textContent = infractionCategoryLabel(category);
    if (category) spanCat.title = category;
    tdCat.appendChild(spanCat);

    const tdReason = document.createElement('td');
    tdReason.setAttribute('data-label', 'Detalhe');
    tdReason.textContent = data.reason != null ? String(data.reason) : '';

    tr.appendChild(tdUser);
    tr.appendChild(tdMsg);
    tr.appendChild(tdCat);
    tr.appendChild(tdReason);

    correlationMessagesTableBody.prepend(tr);

    flaggedMessageTimers[timerKey] = setTimeout(() => {
        tr.remove();
        delete flaggedMessageTimers[timerKey];
    }, 60 * 1000);

    if (correlationMessagesTableBody.children.length > 50) {
        correlationMessagesTableBody.lastChild.remove();
    }
}

// Trata menção a palavra-chave: marca o usuário e fixa o comentário.
function handleKeywordMention(data) {
    if (!data) {
        return;
    }

    rememberLiveUser(data);
    markUserRed(data.uniqueId || '');

    addPinnedCommentToList({
        uniqueId: data.uniqueId,
        nickname: data.nickname,
        isFollower: data.isFollower,
        comment: data.comment,
        pinId: `keyword-${data.keyword || 'target'}-${data.uniqueId || 'anon'}-${data.timestamp || Date.now()}`,
        timestamp: data.timestamp || Date.now()
    });
}

// Adiciona/atualiza uma correlação entre presente e pergunta e acopla na fila principal.
function addCorrelationMessageToList(data) {
    attachCorrelationToTargetGiftRow(data);

    if (!correlationMessagesTableBody) {
        return;
    }

    const correlationId = String(data.correlationId || '').trim();
    if (correlationId) {
        const existing = Array.from(correlationMessagesTableBody.children).find((row) => row.dataset.correlationId === correlationId);
        if (existing) {
            existing.remove();
        }
    }

    const tr = document.createElement('tr');
    tr.className = 'flagged-message-row';
    if (correlationId) {
        tr.dataset.correlationId = correlationId;
    }
    if (data.replacement) {
        tr.classList.add('blink-row');
        setTimeout(() => tr.classList.remove('blink-row'), 1800);
    }

    const tdGiftUser = document.createElement('td');
    tdGiftUser.setAttribute('data-label', 'Usuário');
    const spanGiftUser = document.createElement('span');
    spanGiftUser.className = 'user-name';
    const userLabel = data.giftNickname || data.giftUserId || 'Nao identificado';
    spanGiftUser.textContent = data.giftUserId
        ? `${userLabel} (@${data.giftUserId})`
        : userLabel;
    tdGiftUser.appendChild(spanGiftUser);

    const tdQuestion = document.createElement('td');
    tdQuestion.setAttribute('data-label', 'Mensagem');
    tdQuestion.className = 'comment-cell';
    tdQuestion.textContent = data.question || '[pergunta não encontrada]';

    const tdConfidence = document.createElement('td');
    tdConfidence.setAttribute('data-label', 'Tipo');
    const confidenceBadge = document.createElement('span');
    confidenceBadge.className = 'infraction-category';
    const pct = Number.isFinite(Number(data.score)) && Number(data.score) > 0
        ? ` · ${Math.round(Number(data.score) * 100)}%`
        : '';
    confidenceBadge.textContent = `${String(data.confidence || 'medium').toUpperCase()}${pct}`;
    tdConfidence.appendChild(confidenceBadge);

    const tdMethod = document.createElement('td');
    tdMethod.setAttribute('data-label', 'Detalhe');
    const srcLabel = data.modelSource === 'rf-org' ? 'floresta treinada' : String(data.method || 'random-forest');
    tdMethod.textContent = data.replacement ? `${srcLabel} (ajustada)` : srcLabel;

    tr.appendChild(tdGiftUser);
    tr.appendChild(tdQuestion);
    tr.appendChild(tdConfidence);
    tr.appendChild(tdMethod);

    correlationMessagesTableBody.prepend(tr);
    if (correlationMessagesTableBody.children.length > 50) {
        correlationMessagesTableBody.lastChild.remove();
    }
}

function findMatchingTargetGiftRowForCorrelation(data) {
    if (!userTableBody || !data) return null;
    const rows = Array.from(userTableBody.querySelectorAll('.user-row'));
    if (!rows.length) return null;

    const correlationId = String(data.correlationId || '').trim();
    if (correlationId) {
        const bound = rows.find(r => r.dataset.correlationId === correlationId);
        if (bound) return bound;
    }

    const uid = String(data.giftUserId || '').trim().toLowerCase();
    const giftName = String(data.giftName || '').trim();
    const translatedGift = translateGiftName(giftName);

    const matches = rows.filter(row => {
        const rowUid = String(row.getAttribute('data-id') || '').trim().toLowerCase();
        if (uid && rowUid !== uid) return false;
        const rowGift = String(row.dataset.giftName || row.querySelector('.gift-name-cell')?.innerText || '').trim();
        if (!giftName || !rowGift) return true;
        return giftMatchesTarget(rowGift, giftName) ||
            giftMatchesTarget(giftName, rowGift) ||
            giftMatchesTarget(rowGift, translatedGift) ||
            giftMatchesTarget(translatedGift, rowGift);
    });

    if (!matches.length) return null;
    const unbound = matches.filter(r => !r.dataset.correlationId);
    const unconfirmed = matches.filter(r => r.dataset.corrConfirmed !== 'true');
    const pool = unbound.length ? unbound : (unconfirmed.length ? unconfirmed : matches);
    // Escolhe a linha mais recente pelo timestamp (não pela posição no DOM,
    // pois "fura fila" move linhas prioritárias para o topo da tabela).
    return pool.reduce((best, row) => {
        const bestTs = Number(best.dataset.receivedAt || best.dataset.addedAt || 0);
        const rowTs = Number(row.dataset.receivedAt || row.dataset.addedAt || 0);
        return rowTs >= bestTs ? row : best;
    });
}

function attachCorrelationToTargetGiftRow(data) {
    const row = findMatchingTargetGiftRowForCorrelation(data);
    if (!row || !data || !data.question) return false;
    if (data.replacement && row.dataset.corrDecided === 'true') return false;
    const giftCell = row.querySelector('.gift-name-cell');
    if (!giftCell) return false;

    const pureGift = row.dataset.giftName || giftCell.textContent || '';
    row.dataset.giftName = pureGift;
    const correlationId = String(data.correlationId || '').trim();
    if (correlationId) {
        row.dataset.correlationId = correlationId;
    }

    const existingBox = giftCell.querySelector('.corr-inline-box');
    if (existingBox) {
        existingBox.remove();
    } else {
        giftCell.textContent = '';
        const primarySpan = document.createElement('span');
        primarySpan.className = 'gift-primary-name';
        primarySpan.textContent = pureGift;
        giftCell.appendChild(primarySpan);
    }

    const box = document.createElement('div');
    box.className = 'corr-inline-box';

    const head = document.createElement('div');
    head.className = 'corr-inline-head';

    const scoreSpan = document.createElement('span');
    scoreSpan.className = 'corr-inline-score';
    const pct = Number.isFinite(Number(data.score)) && Number(data.score) > 0
        ? ` (${Math.round(Number(data.score) * 100)}%)`
        : '';
    scoreSpan.textContent = `💬 Pergunta sugerida${pct}`;
    head.appendChild(scoreSpan);

    const bar = document.createElement('div');
    bar.className = 'corr-feedback-bar';

    const questionDiv = document.createElement('div');
    questionDiv.className = 'corr-inline-question';
    questionDiv.textContent = data.question;

    const altList = document.createElement('div');
    altList.className = 'corr-alt-list';
    altList.hidden = true;

    const confirmBtn = document.createElement('button');
    confirmBtn.type = 'button';
    confirmBtn.className = 'corr-fb-btn confirm';
    confirmBtn.textContent = '✓';
    confirmBtn.title = 'Confirmar pergunta certa (ensina o Random Forest)';
    confirmBtn.addEventListener('click', () => {
        submitCorrelationFeedback(correlationId, 'confirm', Number(data.selectedSlot) || 0, row);
    });
    bar.appendChild(confirmBtn);

    const alts = Array.isArray(data.alternatives) ? data.alternatives : [];
    if (alts.length > 0 && correlationId) {
        const swapBtn = document.createElement('button');
        swapBtn.type = 'button';
        swapBtn.className = 'corr-fb-btn swap';
        swapBtn.textContent = '🔄';
        swapBtn.title = 'Escolher outra mensagem recente deste doador';
        swapBtn.addEventListener('click', () => {
            altList.hidden = !altList.hidden;
        });
        bar.appendChild(swapBtn);

        for (const alt of alts) {
            const optBtn = document.createElement('button');
            optBtn.type = 'button';
            optBtn.className = 'corr-alt-btn';
            optBtn.textContent = `↪ ${alt.comment}`;
            optBtn.addEventListener('click', () => {
                altList.hidden = true;
                submitCorrelationFeedback(correlationId, 'select', Number(alt.slot) || 0, row, alt.comment);
            });
            altList.appendChild(optBtn);
        }
    }

    const rejectBtn = document.createElement('button');
    rejectBtn.type = 'button';
    rejectBtn.className = 'corr-fb-btn reject';
    rejectBtn.textContent = '✕';
    rejectBtn.title = 'Descartar sugestão incorreta';
    rejectBtn.addEventListener('click', () => {
        submitCorrelationFeedback(correlationId, 'reject', Number(data.selectedSlot) || 0, row);
    });
    bar.appendChild(rejectBtn);

    head.appendChild(bar);
    box.appendChild(head);
    box.appendChild(questionDiv);
    if (alts.length > 0) {
        box.appendChild(altList);
    }
    giftCell.appendChild(box);
    return true;
}

async function submitCorrelationFeedback(correlationId, action, selectedSlot, row, optimisticQuestion) {
    if (!correlationId) return;
    const box = row ? row.querySelector('.corr-inline-box') : null;
    if (row) row.dataset.corrDecided = 'true';
    if (action === 'reject') {
        if (box) box.remove();
        if (row) delete row.dataset.corrConfirmed;
    } else if (box) {
        box.classList.add('confirmed');
        if (row) row.dataset.corrConfirmed = 'true';
        const scoreEl = box.querySelector('.corr-inline-score');
        if (scoreEl) scoreEl.textContent = '✓ Pergunta confirmada';
        if (optimisticQuestion) {
            const qEl = box.querySelector('.corr-inline-question');
            if (qEl) qEl.textContent = optimisticQuestion;
        }
    }

    try {
        const res = await fetch('/api/correlations/feedback', {
            method: 'POST',
            headers: { 'Content-Type': 'application/json' },
            body: JSON.stringify({
                live: sorteioLivePin || '',
                correlationId,
                action,
                selectedSlot: Number(selectedSlot) || 0
            })
        });
        if (res.ok) {
            const payload = await res.json().catch(() => null);
            if (payload) {
                applyCorrelationFeedbackSync(payload);
            }
            loadCorrelationModelStatus();
        }
    } catch (error) {
        console.error('[Frontend] Erro ao enviar feedback de correlação:', error);
    }
}

function applyCorrelationFeedbackSync(data) {
    if (!data || !data.correlationId || !userTableBody) return;
    const row = Array.from(userTableBody.querySelectorAll('.user-row'))
        .find(r => r.dataset.correlationId === String(data.correlationId));
    if (!row) return;
    const box = row.querySelector('.corr-inline-box');
    row.dataset.corrDecided = 'true';
    if (data.action === 'reject') {
        if (box) box.remove();
        delete row.dataset.corrConfirmed;
        return;
    }
    if (box) {
        box.classList.add('confirmed');
        row.dataset.corrConfirmed = 'true';
        const scoreEl = box.querySelector('.corr-inline-score');
        if (scoreEl) scoreEl.textContent = '✓ Pergunta confirmada';
        if (data.question) {
            const qEl = box.querySelector('.corr-inline-question');
            if (qEl) qEl.textContent = data.question;
        }
    }
}

async function loadCorrelationModelStatus() {
    const badge = document.getElementById('correlationModelBadge');
    if (!badge) return;
    try {
        const res = await fetch('/api/correlations/model');
        if (!res.ok) return;
        const status = await res.json();
        if (status.activeSource === 'trained') {
            const acc = Math.round((Number(status.top1Accuracy) || 0) * 100);
            badge.textContent = `🌲 Floresta treinada · ${status.groupCount || status.trainedGroups || 0} feedback(s) (${acc}%)`;
        } else if (Number(status.groupCount) > 0) {
            badge.textContent = `🌲 Modelo base · ${status.groupCount} feedback(s) salvo(s)`;
        } else {
            badge.textContent = '🌲 Modelo base ativo';
        }
    } catch (_) {
        // Silencioso se offline
    }
}

// Destaca em vermelho as linhas de um usuário (presentes alvo e recebidos).
function markUserRed(uniqueId) {
    const targetId = String(uniqueId).toLowerCase();
    const targetRows = document.querySelectorAll('.user-row, .gift-row[data-target-gift="true"]');

    targetRows.forEach(row => {
        const rowId = String(row.getAttribute('data-id')).toLowerCase();
        if (rowId === targetId) {
            row.classList.add('red');
        }
    });
}

// Remove manualmente um presente alvo da fila, marcando-o como respondido.
function removeUser(uniqueId, giftName, button) {
    const tr = button.closest('.user-row');
    if (tr) {
        const timerKey = tr.dataset.historyId ? `history:${tr.dataset.historyId}` : `${uniqueId}-${giftName}`;
        if (autoRemoveTimers[timerKey]) {
            clearTimeout(autoRemoveTimers[timerKey]);
            delete autoRemoveTimers[timerKey];
        }
        markTargetGiftAnswered(tr.dataset.historyId, 'manual');
        tr.remove();
        reorderGiftQueue();
        if (activeModalType === 'target-gifts') {
            renderGiftHistory();
        }
    }
}

// Carrega o estado inicial (conexão, presentes, pendentes, ranking e metas).
async function loadInitialState() {
    try {
        const response = await fetch('/api/state');
        const payload = await response.json();

        if (payload.connected && payload.username) {
            console.log('[Frontend] loadInitialState: já conectado a', payload.username, '- carregando presentes...');
            usernameInput.value = payload.username;
            applyConnectedState(payload.username);
            await Promise.all([
                loadAllGifts(),
                loadPendingTargetGifts(),
                loadPinnedComments(),
                loadRanking()
            ]);
        }

        // Carrega ranking mesmo desconectado (vazio se não houver live).
        loadRanking();
        loadForecast();
        loadSorteio();
        loadEnquete();
        loadCorrelationModelStatus();
    } catch (error) {
        setStatus('Servidor indisponível', 'error');
    }
}

function hideForecast() {
    const section = document.getElementById('forecastSection');
    if (section) {
        section.hidden = true;
    }
}

function forecastNumber(horizon, key) {
    const value = horizon && Number(horizon[key]);
    return Number.isFinite(value) ? value.toLocaleString('pt-BR') : '—';
}

function fillForecastCard(id, horizon) {
    const root = document.getElementById(id);
    if (!root) {
        return;
    }
    for (const key of ['messages', 'likes', 'giftUnits', 'giftDiamonds']) {
        const node = root.querySelector(`[data-metric="${key}"]`);
        if (node) {
            node.textContent = forecastNumber(horizon, key);
        }
    }
}

function renderForecast(payload) {
    const section = document.getElementById('forecastSection');
    const note = document.getElementById('forecastNote');
    const grid = document.getElementById('forecastGrid');
    if (!section || !note || !grid) {
        return;
    }
    const status = payload && payload.status;
    if (!status || status === 'disabled' || status === 'idle') {
        section.hidden = true;
        return;
    }
    const currentLive = (usernameInput?.value || '').trim().replace(/^@/, '').toLowerCase();
    const forecastLive = (payload.liveName || '').trim().replace(/^@/, '').toLowerCase();
    if (currentLive && forecastLive && currentLive !== forecastLive) {
        return;
    }
    section.hidden = false;
    if (status === 'collecting') {
        grid.hidden = true;
        note.textContent = 'Coletando o ritmo desta live';
        return;
    }
    if (status !== 'ready') {
        grid.hidden = true;
        note.textContent = 'Previsão indisponível';
        return;
    }
    grid.hidden = false;
    const horizons = payload.horizons || [];
    fillForecastCard('forecast5', horizons.find((item) => item.minutes === 5));
    fillForecastCard('forecast10', horizons.find((item) => item.minutes === 10));
    const computed = payload.computedAt ? new Date(payload.computedAt) : null;
    note.textContent = computed && !Number.isNaN(computed.getTime())
        ? `Atualizado às ${computed.toLocaleTimeString('pt-BR', { hour: '2-digit', minute: '2-digit' })}`
        : '';
}

async function loadForecast() {
    try {
        const response = await fetch('/api/forecast');
        if (!response.ok) {
            hideForecast();
            return;
        }
        renderForecast(await response.json());
    } catch (error) {
        hideForecast();
    }
}

// Assina todos os eventos SSE do servidor e liga seus handlers.
function setupEventStream() {
    const eventSource = window.TLMAuth
        ? window.TLMAuth.createEventStream()
        : new EventSource('/events');
    // A Fila PIX (pix.js) assina os próprios eventos neste mesmo stream.
    window.__tlmEventStream = eventSource;

    eventSource.addEventListener('server-state', event => {
        const data = JSON.parse(event.data);
        if (data.connected && data.username) {
            usernameInput.value = data.username;
            applyConnectedState(data.username);
        } else {
            applyDisconnectedState('Desconectado pelo usuário');
        }
    });

    eventSource.addEventListener('connection-status', event => {
        handleConnectionStatus(JSON.parse(event.data));
    });

    eventSource.addEventListener('new-chat-message', event => {
        handleNewChatMessage(JSON.parse(event.data));
    });

    eventSource.addEventListener('live-user-connected', event => {
        rememberLiveUser(JSON.parse(event.data));
    });

    eventSource.addEventListener('new-follower', event => {
        rememberLiveUser(JSON.parse(event.data));
    });

    eventSource.addEventListener('new-social-event', event => {
        rememberLiveUser(JSON.parse(event.data));
    });

    eventSource.addEventListener('new-gift-user', event => {
        try {
            const payload = JSON.parse(event.data);
            addUserToList(payload);
            if (window.TLMAlerts && typeof window.TLMAlerts.onTargetGift === 'function') {
                window.TLMAlerts.onTargetGift(payload);
            }
        } catch (error) {
            console.error('[Frontend] Falha ao registrar presente alvo:', error, event.data);
        }
    });

    eventSource.addEventListener('any-gift-received', event => {
        try {
            addAllGiftToList(JSON.parse(event.data));
        } catch (error) {
            console.error('[Frontend] Falha ao registrar presente:', error, event.data);
        }
    });

    eventSource.addEventListener('gifts-list', event => {
        const data = JSON.parse(event.data);
        populateAvailableGifts(data.gifts || data);
    });

    eventSource.addEventListener('pinned-comment', event => {
        try {
            addPinnedCommentToList(JSON.parse(event.data));
        } catch (error) {
            console.error('[Frontend] Falha ao registrar comentário fixado:', error, event.data);
        }
    });

    eventSource.addEventListener('flagged-message', event => {
        try {
            addFlaggedMessageToList(JSON.parse(event.data));
        } catch (error) {
            console.error('[Frontend] Falha ao registrar alerta:', error, event.data);
        }
    });

    eventSource.addEventListener('gift-question-correlation', event => {
        try {
            const payload = JSON.parse(event.data);
            addCorrelationMessageToList(payload);
            if (window.TLMAlerts && typeof window.TLMAlerts.onCorrelation === 'function') {
                window.TLMAlerts.onCorrelation(payload);
            }
        } catch (error) {
            console.error('[Frontend] Falha ao registrar correlação:', error, event.data);
        }
    });

    eventSource.addEventListener('correlation-feedback', event => {
        try {
            applyCorrelationFeedbackSync(JSON.parse(event.data));
            loadCorrelationModelStatus();
        } catch (error) {
            console.error('[Frontend] Falha ao sincronizar feedback de correlação:', error);
        }
    });

    eventSource.addEventListener('keyword-mention', event => {
        handleKeywordMention(JSON.parse(event.data));
    });

    eventSource.addEventListener('mark-user-red', event => {
        markUserRed(JSON.parse(event.data));
    });

    eventSource.addEventListener('settings-update', event => {
        renderTargetGifts();
    });

    eventSource.addEventListener('engagement-forecast', event => {
        try {
            renderForecast(JSON.parse(event.data));
        } catch (error) {
            console.error('[Frontend] Falha ao processar previsão:', error);
        }
    });

    eventSource.addEventListener('sorteio-state', event => {
        handleSorteioStateEvent(JSON.parse(event.data));
    });

    eventSource.addEventListener('sorteio-participant', event => {
        handleSorteioParticipantEvent(JSON.parse(event.data));
    });

    eventSource.addEventListener('sorteio-result', event => {
        handleSorteioResultEvent(JSON.parse(event.data));
    });

    eventSource.addEventListener('enquete-state', event => {
        handleEnqueteStateEvent(JSON.parse(event.data));
    });

    eventSource.addEventListener('enquete-vote', event => {
        handleEnqueteVoteEvent(JSON.parse(event.data));
    });

    eventSource.addEventListener('enquete-result', event => {
        const payload = JSON.parse(event.data);
        handleEnqueteResultEvent(payload);
        if (window.TLMAlerts && typeof window.TLMAlerts.onEnqueteResult === 'function') {
            window.TLMAlerts.onEnqueteResult(payload);
        }
    });

    eventSource.onerror = () => {
        setStatus('Reconectando ao servidor...', 'reconnecting');
    };
}

// --- Ranking Inteligente ---
// Retorna a classe CSS do badge conforme o nível de risco.
function riskBadgeClass(level) {
    const map = {
        'none': 'risk-none',
        'low': 'risk-low',
        'medium': 'risk-medium',
        'high': 'risk-high',
        'critical': 'risk-critical'
    };
    return map[level] || 'risk-none';
}

// Retorna o rótulo traduzido do nível de risco.
function riskLabel(level) {
    const map = {
        'none': 'Nenhum',
        'low': 'Baixo',
        'medium': 'Médio',
        'high': 'Alto',
        'critical': 'Crítico'
    };
    return map[level] || (level || 'Nenhum');
}

// Busca e renderiza o ranking no modo atual.
async function loadRanking() {
    if (!rankingTableBody) return;
    try {
        const response = await fetch('/api/ranking?mode=' + encodeURIComponent(rankingMode));
        const data = await response.json();
        renderRanking(data);
    } catch (error) {
        console.error('[Frontend] Falha ao carregar ranking:', error);
    }
}

// Tiers visuais do top 3 no modo TikTok — espelham os badges do ranking
// in-room da live no TikTok (presentes LIVE Ranking Crown/Headband/Medal).
const TIKTOK_TIER_ICONS = {
    crown:    { icon: '👑', cls: 'rank-top-1', label: 'Coroa do Ranking (1º lugar)' },
    headband: { icon: '🎀', cls: 'rank-top-2', label: 'Faixa do Ranking (2º lugar)' },
    medal:    { icon: '🏅', cls: 'rank-top-3', label: 'Medalha do Ranking (3º lugar)' }
};

// Renderiza a tabela de ranking (engajamento ou TikTok).
function renderRanking(ranking) {
    if (!rankingTableBody) return;
    rankingTableBody.innerHTML = '';
    const isTikTok = (ranking.mode || rankingMode) === 'tiktok';
    if (rankingScoreTh) {
        rankingScoreTh.textContent = isTikTok ? 'Valor 💎' : 'Score';
    }
    const rows = ranking.userRanks || ranking.userRanks || [];
    if (!rows.length) {
        const tr = document.createElement('tr');
        const td = document.createElement('td');
        td.colSpan = 9;
        td.style.textAlign = 'center';
        td.style.color = 'var(--text-muted)';
        td.textContent = isTikTok
            ? 'Nenhum presente recebido ainda — o ranking TikTok ordena pelo valor (💎) dos presentes.'
            : 'Sem dados de engajamento ainda.';
        tr.appendChild(td);
        rankingTableBody.appendChild(tr);
        return;
    }
    rows.forEach((user, index) => {
        const tr = document.createElement('tr');
        tr.className = 'user-row';
        tr.dataset.uniqueId = user.uniqueId || '';

        // Pódio do modo TikTok: destaca as 3 primeiras posições.
        const tier = isTikTok ? TIKTOK_TIER_ICONS[user.tier] : null;
        if (tier) tr.classList.add(tier.cls);

        const tdRank = document.createElement('td');
        tdRank.setAttribute('data-label', '#');
        tdRank.className = 'ranking-rank';
        if (tier) {
            const span = document.createElement('span');
            span.className = 'rank-tier';
            span.title = tier.label;
            span.textContent = tier.icon + ' ' + (index + 1);
            tdRank.appendChild(span);
        } else {
            tdRank.textContent = String(index + 1);
        }
        tr.appendChild(tdRank);

        const tdUser = document.createElement('td');
        tdUser.setAttribute('data-label', 'Usuário');
        const spanUser = document.createElement('span');
        spanUser.className = 'user-name';
        spanUser.style.cursor = 'pointer';
        spanUser.textContent = (user.nickname || user.uniqueId || 'Nao identificado');
        spanUser.addEventListener('click', () => {
            if (user.uniqueId) {
                openProfile(user.uniqueId);
            }
        });
        tdUser.appendChild(spanUser);
        tr.appendChild(tdUser);

        const tdScore = document.createElement('td');
        tdScore.setAttribute('data-label', isTikTok ? 'Valor 💎' : 'Score');
        tdScore.textContent = isTikTok
            ? String(user.diamonds || 0)
            : (user.score != null ? user.score.toFixed(1) : '0');
        tr.appendChild(tdScore);

        const tdGifts = document.createElement('td');
        tdGifts.setAttribute('data-label', 'Presentes');
        tdGifts.textContent = String(user.giftCount || 0);
        tr.appendChild(tdGifts);

        const tdDiamonds = document.createElement('td');
        tdDiamonds.setAttribute('data-label', '💎');
        tdDiamonds.textContent = String(user.diamonds || 0);
        tr.appendChild(tdDiamonds);

        const tdShares = document.createElement('td');
        tdShares.setAttribute('data-label', 'Compart.');
        tdShares.textContent = String(user.shareCount || 0);
        tr.appendChild(tdShares);

        const tdMessages = document.createElement('td');
        tdMessages.setAttribute('data-label', 'Mensagens');
        tdMessages.textContent = String(user.messageCount || 0);
        tr.appendChild(tdMessages);

        const tdQuestions = document.createElement('td');
        tdQuestions.setAttribute('data-label', 'Perguntas');
        tdQuestions.textContent = String(user.questionCount || 0);
        tr.appendChild(tdQuestions);

        const tdLikes = document.createElement('td');
        tdLikes.setAttribute('data-label', 'Curtidas');
        tdLikes.textContent = String(user.likeCount || 0);
        tr.appendChild(tdLikes);

        rankingTableBody.appendChild(tr);
    });

    // Total de curtidas da sala (contador acumulado reportado pelo stream).
    if (ranking.totalLikes > 0) {
        const trTotal = document.createElement('tr');
        trTotal.style.fontWeight = '600';
        const tdLabel = document.createElement('td');
        tdLabel.colSpan = 8;
        tdLabel.style.textAlign = 'right';
        tdLabel.textContent = 'Total de curtidas da live:';
        const tdValue = document.createElement('td');
        tdValue.textContent = String(ranking.totalLikes);
        trTotal.appendChild(tdLabel);
        trTotal.appendChild(tdValue);
        rankingTableBody.appendChild(trTotal);
    }

    // Total de valor (💎) dos presentes da live.
    if (ranking.totalGiftValue > 0) {
        const trTotal = document.createElement('tr');
        trTotal.style.fontWeight = '600';
        const tdLabel = document.createElement('td');
        tdLabel.colSpan = 8;
        tdLabel.style.textAlign = 'right';
        tdLabel.textContent = 'Total de valor dos presentes:';
        const tdValue = document.createElement('td');
        tdValue.textContent = String(ranking.totalGiftValue) + ' 💎';
        trTotal.appendChild(tdLabel);
        trTotal.appendChild(tdValue);
        rankingTableBody.appendChild(trTotal);
    }
}

// Escapa caracteres HTML para inserção segura.
function escapeHtml(value) {
    return String(value)
        .replace(/&/g, '&amp;')
        .replace(/</g, '&lt;')
        .replace(/>/g, '&gt;')
        .replace(/"/g, '&quot;')
        .replace(/'/g, '&#39;');
}

// Garante a visibilidade da seção "todos os presentes".
function updateAllGiftsVisibility() {
    if (!allGiftsSection || !allGiftsTableContainer) return;
    // Sempre manter a tabela de todos os presentes visível,
    // mesmo quando há presentes alvos configurados.
    allGiftsSection.style.display = '';
    allGiftsTableContainer.style.display = '';
}

// Renderiza os chips de presentes alvo e alterna fura fila ao clique.
function renderTargetGifts() {
    if (!targetGiftsList) return;
    targetGiftsList.innerHTML = '';

    fetch('/api/settings')
        .then(r => r.json())
        .then(settings => {
            const gifts = settings.targetGifts || [];
            const priorities = settings.targetGiftPriorities || {};
            targetGiftTagsCache = { ...(settings.targetGiftTags || {}) };
            applyTargetExpirationFromSettings(settings);
            gifts.forEach(giftName => {
                const span = document.createElement('span');
                span.className = 'target-gift-chip';
                if (priorities[giftName]) {
                    span.classList.add('priority');
                }
                span.title = 'Clique para alternar fura fila (⚡ entra no topo da fila)';
                const label = document.createElement('span');
                label.textContent = `${giftName} × ${settings.targetGiftQuantities?.[giftName] || 1}`;
                span.appendChild(label);
                const tagText = targetGiftTagsCache[giftName];
                if (tagText) {
                    const tagLabel = document.createElement('span');
                    tagLabel.className = 'chip-tag';
                    tagLabel.textContent = `🏷 ${tagText}`;
                    span.appendChild(tagLabel);
                }
                const tagBtn = document.createElement('button');
                tagBtn.type = 'button';
                tagBtn.classList.add('owner-control');
                tagBtn.className = 'chip-tag-btn';
                tagBtn.textContent = '🏷';
                tagBtn.setAttribute('aria-label', `Editar tag de ${giftName}`);
                tagBtn.title = 'Editar tag (texto exibido na coluna Fila)';
                tagBtn.addEventListener('click', (e) => {
                    e.stopPropagation();
                    editTargetGiftTag(giftName, span);
                });
                span.appendChild(tagBtn);
                const btn = document.createElement('button');
                btn.type = 'button';
                btn.classList.add('owner-control');
                btn.textContent = '×';
                btn.setAttribute('aria-label', `Remover ${giftName}`);
                btn.addEventListener('click', (e) => {
                    e.stopPropagation();
                    removeTargetGift(giftName);
                });
                span.appendChild(btn);
                span.addEventListener('click', () => toggleTargetGiftPriority(giftName));
                targetGiftsList.appendChild(span);
            });
            updateAllGiftsVisibility();
            reorderGiftQueue();
        })
        .catch(() => {});
}

// Remove um presente alvo das configurações.
async function removeTargetGift(giftToRemove) {
    console.log('Removing target gift:', giftToRemove);
    try {
        const response = await fetch('/api/settings');
        const settings = await response.json();
        const gifts = settings.targetGifts || [];
        const updatedGifts = gifts.filter(g => g !== giftToRemove);
        const quantities = { ...settings.targetGiftQuantities };
        delete quantities[giftToRemove];
        const priorities = { ...(settings.targetGiftPriorities || {}) };
        delete priorities[giftToRemove];
        const tags = { ...(settings.targetGiftTags || {}) };
        delete tags[giftToRemove];

        const res = await fetch('/api/settings', {
            method: 'POST',
            headers: { 'Content-Type': 'application/json' },
            body: JSON.stringify({ ...settings, targetGifts: updatedGifts, targetGiftQuantities: quantities, targetGiftPriorities: priorities, targetGiftTags: tags })
        });
        if (res.ok) {
            console.log('Successfully removed target gift:', giftToRemove);
            renderTargetGifts();
        } else {
            console.error('Failed to remove target gift:', await res.text());
        }
    } catch (e) {
        console.error('Erro ao remover presente alvo:', e);
    }
}

// Fura fila por tipo de presente: alterna o flag nas settings (chip vermelho).
// Presentes deste tipo que chegarem na live já entram no topo da fila.
async function toggleTargetGiftPriority(giftName) {
    try {
        const response = await fetch('/api/settings');
        const settings = await response.json();
        const priorities = { ...(settings.targetGiftPriorities || {}) };
        if (priorities[giftName]) {
            delete priorities[giftName];
        } else {
            priorities[giftName] = true;
        }
        const res = await fetch('/api/settings', {
            method: 'POST',
            headers: { 'Content-Type': 'application/json' },
            body: JSON.stringify({ ...settings, targetGiftPriorities: priorities })
        });
        if (!res.ok) {
            console.error('Failed to toggle target gift priority:', await res.text());
        }
        // renderTargetGifts() is triggered by the SSE 'settings-update' event.
    } catch (e) {
        console.error('Erro ao alternar fura fila do presente alvo:', e);
    }
}

// Salva a tag escrita de um presente alvo nas settings (texto exibido na
// coluna Fila em todos os presentes deste tipo). Tag vazia remove a entrada.
async function setTargetGiftTag(giftName, tag) {
    try {
        const response = await fetch('/api/settings');
        const settings = await response.json();
        const tags = { ...(settings.targetGiftTags || {}) };
        const trimmed = String(tag || '').trim();
        if (trimmed) {
            tags[giftName] = trimmed;
        } else {
            delete tags[giftName];
        }
        const res = await fetch('/api/settings', {
            method: 'POST',
            headers: { 'Content-Type': 'application/json' },
            body: JSON.stringify({ ...settings, targetGiftTags: tags })
        });
        if (!res.ok) {
            console.error('Failed to set target gift tag:', await res.text());
            renderTargetGifts();
        }
        // renderTargetGifts() is triggered by the SSE 'settings-update' event.
    } catch (e) {
        console.error('Erro ao salvar tag do presente alvo:', e);
        renderTargetGifts();
    }
}

// Troca o rótulo da tag do chip por um input inline (Enter salva, Esc cancela).
function editTargetGiftTag(giftName, chip) {
    if (chip.querySelector('.chip-tag-input')) {
        return;
    }
    const current = targetGiftTagsCache[giftName] || '';
    const input = document.createElement('input');
    input.type = 'text';
    input.className = 'chip-tag-input';
    input.maxLength = 40;
    input.value = current;
    input.setAttribute('aria-label', `Tag de ${giftName}`);
    let done = false;
    const finish = (save) => {
        if (done) {
            return;
        }
        done = true;
        if (save && input.value.trim() !== current) {
            setTargetGiftTag(giftName, input.value);
        } else {
            renderTargetGifts();
        }
    };
    input.addEventListener('click', (e) => e.stopPropagation());
    input.addEventListener('keydown', (e) => {
        e.stopPropagation();
        if (e.key === 'Enter') {
            finish(true);
        } else if (e.key === 'Escape') {
            finish(false);
        }
    });
    input.addEventListener('blur', () => finish(true));
    const existing = chip.querySelector('.chip-tag');
    if (existing) {
        chip.replaceChild(input, existing);
    } else {
        chip.insertBefore(input, chip.querySelector('.chip-tag-btn'));
    }
    if (typeof input.focus === 'function') {
        input.focus();
    }
}

// Carrega a lista de presentes disponíveis e preenche os selects.
async function loadAvailableGifts() {
    if (!availableGiftSelect) return;
    try {
        const response = await fetch('/api/available-gifts');
        if (!response.ok) return;
        const gifts = await response.json();
        populateAvailableGifts(gifts);
    } catch (e) {
        console.error('Erro ao carregar presentes disponíveis:', e);
    }
}

// Define o valor de um select, criando uma opção dinâmica se necessário.
function setSelectValue(el, value) {
    const target = value ? String(value) : '';
    el.querySelectorAll('option[data-dynamic]').forEach(o => o.remove());
    if (target && !el.querySelector(`option[value="${CSS.escape(target)}"]`)) {
        const option = document.createElement('option');
        option.value = target;
        option.textContent = translateGiftName(target);
        option.dataset.dynamic = '1';
        el.appendChild(option);
    }
    el.value = target;
}

// Preenche o select de presentes alvos com opções traduzidas.
function populateAvailableGifts(gifts) {
    if (!Array.isArray(gifts) || gifts.length === 0) {
        return;
    }
    const unique = [...new Set(gifts.map(gift => String(gift || '').trim()).filter(Boolean))];
    unique.sort((a, b) => a.localeCompare(b, 'pt'));
    const selects = [
        { el: availableGiftSelect, placeholder: 'Selecione um presente...' }
    ];
    for (const { el, placeholder } of selects) {
        if (!el) continue;
        const current = el.value;
        el.innerHTML = `<option value="">${placeholder}</option>`;
        unique.forEach(gift => {
            const option = document.createElement('option');
            // value mantém o nome original (ING) para o backend reconhecer o presente na live;
            // a exibição é traduzida para PT-BR, mas o nome original é mantido entre parênteses:
            // a busca por digitação do <select> só procura no texto visível, então assim
            // encontra o presente pelo nome PT-BR OU inglês (ex.: digitar "soccer" acha
            // "Bola de Futebol (Soccer Ball)").
            const label = translateGiftName(gift);
            option.value = gift;
            option.textContent = label !== gift ? `${label} (${gift})` : label;
            el.appendChild(option);
        });
        if (current) {
            setSelectValue(el, current);
        }
    }
}

// Carrega presentes históricos do banco no frontend (pós-reconexão ou estado inicial).
async function loadAllGifts() {
    if (!allGiftsTableBody) {
        console.error('[Frontend] loadAllGifts: allGiftsTableBody não encontrado.');
        return;
    }
    if (allGiftsTableBody.children.length > 0) {
        return;
    }
    try {
        console.log('[Frontend] loadAllGifts: buscando presentes...');
        const response = await fetch('/api/gifts');
        console.log(`[Frontend] loadAllGifts: status=${response.status}`);
        if (!response.ok) {
            console.error('[Frontend] loadAllGifts: response não ok');
            return;
        }
        const gifts = await response.json();
        if (!Array.isArray(gifts)) {
            console.error('[Frontend] loadAllGifts: payload inválido', gifts);
            return;
        }
        if (allGiftsTableBody.children.length > 0) {
            return;
        }
        console.log(`[Frontend] loadAllGifts: ${gifts.length} presentes recebidos. Exemplo:`, gifts[0]);
        allGiftsTableBody.innerHTML = '';
        gifts.forEach(gift => {
            try {
                addAllGiftToList(gift);
            } catch (e) {
                console.error('[Frontend] loadAllGifts: erro ao adicionar gift:', e, gift);
            }
        });
        console.log(`[Frontend] loadAllGifts: ${gifts.length} presentes renderizados.`);
    } catch (e) {
        console.error('[Frontend] loadAllGifts: erro:', e);
    }
}

// Restaura da API os presentes alvo pendentes na fila.
async function loadPendingTargetGifts() {
    if (!userTableBody) {
        return;
    }
    try {
        const response = await fetch('/api/target-gift-history?pending=1&limit=50');
        if (!response.ok) {
            console.error('[Frontend] loadPendingTargetGifts: status', response.status);
            return;
        }
        const items = await response.json();
        if (!Array.isArray(items)) {
            return;
        }
        // A API já devolve em ordem de fila (fura fila primeiro, depois FIFO
        // por recebido) — renderiza na ordem recebida.
        items.forEach(item => {
            addUserToList({
                uniqueId: item.uniqueId,
                nickname: item.nickname,
                giftName: item.giftName,
                historyId: item.id,
                receivedAt: item.receivedAt,
                isPriority: item.isPriority,
                priorityAt: item.priorityAt
            }, { fromHistory: true });
        });
        reorderGiftQueue();
        console.log(`[Frontend] loadPendingTargetGifts: ${items.length} pendentes restaurados.`);
    } catch (e) {
        console.error('[Frontend] loadPendingTargetGifts: erro:', e);
    }
}

// Busca na API os comentários fixados.
async function loadPinnedCommentsFromApi() {
    try {
        const response = await fetch('/api/pinned-comments?limit=50');
        if (!response.ok) {
            throw new Error(`status ${response.status}`);
        }
        const items = await response.json();
        return Array.isArray(items) ? items : [];
    } catch (error) {
        console.error('[Frontend] Falha ao carregar histórico de comentários fixados:', error);
        return [];
    }
}

// Restaura os comentários fixados do banco na tabela.
async function loadPinnedComments() {
    if (!pinnedCommentsTableBody) {
        return;
    }
    try {
        const items = await loadPinnedCommentsFromApi();
        items.slice().reverse().forEach(item => {
            addPinnedCommentToList(item, { fromHistory: true });
        });
        console.log(`[Frontend] loadPinnedComments: ${items.length} comentários restaurados.`);
    } catch (e) {
        console.error('[Frontend] loadPinnedComments: erro:', e);
    }
}

// Adiciona um presente alvo às configurações com a quantidade informada.
async function addTargetGift() {
    if (isAddingTargetGift) return;
    isAddingTargetGift = true;
    try {
        const value = availableGiftSelect.value.trim();
        if (!value) return;
        if (!targetGiftQuantity.reportValidity()) return;
        const quantity = Number(targetGiftQuantity.value);
        if (!Number.isSafeInteger(quantity) || quantity < 1) {
            alert('Informe uma quantidade inteira maior ou igual a 1.');
            return;
        }
        console.log('Adding target gift:', value);

        const response = await fetch('/api/settings');
        const settings = await response.json();
        const gifts = settings.targetGifts || [];
        const updatedGifts = gifts.includes(value) ? gifts : [...gifts, value];
        const quantities = { ...settings.targetGiftQuantities, [value]: quantity };
        const tags = { ...(settings.targetGiftTags || {}) };
        const tagValue = targetGiftTag ? targetGiftTag.value.trim() : '';
        if (tagValue) {
            tags[value] = tagValue.slice(0, 40);
        }
        const res = await fetch('/api/settings', {
            method: 'POST',
            headers: { 'Content-Type': 'application/json' },
            body: JSON.stringify({ ...settings, targetGifts: updatedGifts, targetGiftQuantities: quantities, targetGiftTags: tags })
        });
        if (res.ok) {
            console.log('Successfully added target gift:', value);
            availableGiftSelect.value = '';
            targetGiftQuantity.value = '1';
            if (targetGiftTag) {
                targetGiftTag.value = '';
            }
            // renderTargetGifts() is triggered by the SSE 'settings-update' event
            // sent by the server after the POST, avoiding a race that duplicates tags.
        } else {
            console.error('Failed to add target gift:', await res.text());
            alert('Não foi possível salvar o presente alvo. Tente novamente.');
        }
    } catch (e) {
        console.error('Erro ao adicionar presente alvo:', e);
        alert('Não foi possível salvar o presente alvo. Tente novamente.');
    } finally {
        isAddingTargetGift = false;
    }
}

addTargetGiftBtn.addEventListener('click', addTargetGift);

// --- Administração: assinantes ---

// Renderiza a tabela de assinantes (excluindo admins).
function renderAdminUsers(users) {
    if (!adminUsersTableBody) return;
    adminUsersTableBody.innerHTML = '';
    const rows = (users || []).filter(user => user.role !== 'admin');
    if (!rows.length) {
        const tr = document.createElement('tr');
        tr.innerHTML = '<td colspan="5">Nenhum assinante cadastrado.</td>';
        adminUsersTableBody.appendChild(tr);
        return;
    }

    rows.forEach(user => {
        const tr = document.createElement('tr');
        tr.innerHTML = `
            <td data-label="E-mail">${escapeHtml(user.email || '—')}</td>
            <td data-label="Nome">${escapeHtml(user.displayName || '—')}</td>
            <td data-label="Status">${user.active ? 'Aprovado' : 'Aguardando aprovação'}</td>
            <td data-label="Observações">${escapeHtml(user.notes || '—')}</td>
            <td data-label="Ações">
                <button class="small-btn secondary-btn" type="button" data-action="toggle">${user.active ? 'Suspender' : 'Aprovar'}</button>
                <button class="small-btn delete-btn" type="button" data-action="delete">Remover</button>
            </td>
        `;
        tr.querySelector('[data-action="toggle"]').addEventListener('click', () => toggleAdminUser(user));
        tr.querySelector('[data-action="delete"]').addEventListener('click', () => deleteAdminUser(user));
        adminUsersTableBody.appendChild(tr);
    });
}

// Busca na API e renderiza a lista de assinantes.
async function loadAdminUsers() {
    if (!adminUsersTableBody) return;
    try {
        const response = await fetch('/api/admin/users');
        if (!response.ok) throw new Error(`status ${response.status}`);
        const payload = await response.json();
        renderAdminUsers(payload.users || []);
    } catch (error) {
        console.error('[Frontend] Falha ao carregar assinantes:', error);
        adminUsersTableBody.innerHTML = '';
        const tr = document.createElement('tr');
        tr.innerHTML = '<td colspan="5">Não foi possível carregar os assinantes.</td>';
        adminUsersTableBody.appendChild(tr);
    }
}

// Cria um novo assinante a partir do formulário.
async function createAdminUser() {
    const email = document.getElementById('newSubscriberEmail')?.value || '';
    const password = document.getElementById('newSubscriberPassword')?.value || '';
    const displayName = document.getElementById('newSubscriberName')?.value || '';
    const notes = document.getElementById('newSubscriberNotes')?.value || '';
    const body = { email, password, displayName, notes };
    try {
        const response = await fetch('/api/admin/users', {
            method: 'POST',
            headers: { 'Content-Type': 'application/json' },
            body: JSON.stringify(body),
        });
        const payload = await response.json();
        if (!response.ok) {
            throw new Error(payload.error || `status ${response.status}`);
        }
        document.getElementById('newSubscriberEmail').value = '';
        document.getElementById('newSubscriberPassword').value = '';
        document.getElementById('newSubscriberName').value = '';
        document.getElementById('newSubscriberNotes').value = '';
        loadAdminUsers();
    } catch (error) {
        alert(error.message || 'Não foi possível criar o assinante.');
    }
}

// Ativa/suspende um assinante.
async function toggleAdminUser(user) {
    try {
        const response = await fetch('/api/admin/users/update', {
            method: 'PATCH',
            headers: { 'Content-Type': 'application/json' },
            body: JSON.stringify({ id: user.id, active: !user.active }),
        });
        const payload = await response.json();
        if (!response.ok) {
            throw new Error(payload.error || `status ${response.status}`);
        }
        loadAdminUsers();
    } catch (error) {
        alert(error.message || 'Não foi possível atualizar o assinante.');
    }
}

// Remove um assinante após confirmação.
async function deleteAdminUser(user) {
    if (!confirm(`Remover o assinante ${user.email}?`)) return;
    try {
        const response = await fetch('/api/admin/users/delete?id=' + encodeURIComponent(user.id), {
            method: 'POST',
        });
        const payload = await response.json();
        if (!response.ok) {
            throw new Error(payload.error || `status ${response.status}`);
        }
        loadAdminUsers();
    } catch (error) {
        alert(error.message || 'Não foi possível remover o assinante.');
    }
}

// Ajusta a interface conforme sessão e papel (admin) do usuário.
function setupAuthUI(user) {    if (window.TLMAuth && window.TLMAuth.getUser()) {
        if (authUserBar) authUserBar.style.display = 'flex';
        if (authUserEmail) {
            const email = user?.email || 'Usuário';
            authUserEmail.textContent = user?.orgName ? `${email} · ${user.orgName}` : email;
        }
    }
    const authOn = window.TLMAuth && window.TLMAuth.isAuthEnabled();
    const isAdmin = authOn && window.TLMAuth.isAdmin();
    // Dono da organização administra lives e equipe da própria organização.
    const canManage = authOn && window.TLMAuth.canManageOrg();
    if (adminPageBtn) adminPageBtn.style.display = (isAdmin || canManage) ? 'inline-block' : 'none';
    if (adminUsersSection) adminUsersSection.style.display = isAdmin ? 'block' : 'none';
    if (adminLivesSection) adminLivesSection.style.display = canManage ? 'block' : 'none';
}

// ===== Contas restritas da live (live_assistant) =====

// Banner do modo assistente: deixa claro o escopo único da conta e o fato de
// a Fila PIX ser da organização inteira (trade-off aceito).
function showLiveAssistantBanner(live) {
    if (!live || document.getElementById('liveAssistantBanner')) return;
    const banner = document.createElement('div');
    banner.id = 'liveAssistantBanner';
    banner.className = 'live-assistant-banner';
    const strong = document.createElement('strong');
    strong.textContent = 'Conta restrita';
    banner.appendChild(strong);
    banner.appendChild(document.createTextNode(
        ` — acesso somente à live @${live}. Você pode marcar itens como respondidos `
        + '(Fila PIX e presentes alvo); enquetes e sorteios ficam somente para leitura. '
        + 'Observação: a Fila PIX é da organização inteira.'
    ));
    const container = document.querySelector('.container');
    if (!container) return;
    const anchor = container.children && container.children.length > 1 ? container.children[1] : null;
    container.insertBefore(banner, anchor);
}

function laNode(tag, text) {
    const element = document.createElement(tag);
    if (text !== undefined) element.textContent = text;
    return element;
}

async function laApi(path, options) {
    const response = await fetch(path, options);
    const data = await response.json().catch(() => ({}));
    if (!response.ok) throw new Error(data.error || 'Erro HTTP ' + response.status);
    return data;
}

// Seção do dono: contas restritas de cada live autorizada (até 2 por live).
// O dono também gerencia a própria allowlist (POST /api/org/allowed-lives,
// owner-only no backend): adiciona a live monitorada e, ao removê-la, o
// monitoramento para e as contas restritas da live perdem o acesso
// (tenant resolve assistant_revoked e o SSE é derrubado).
async function loadLiveAssistants() {
    const section = document.getElementById('liveAssistantsSection');
    const body = document.getElementById('liveAssistantsBody');
    if (!section || !body) return;
    section.style.display = 'block';
    body.replaceChildren(laNode('p', 'Carregando contas da live...'));
    try {
        const allowed = await laApi('/api/org/allowed-lives');
        const lives = (allowed.lives || []).filter(l => l.active);
        body.replaceChildren();
        if (!lives.length) {
            body.appendChild(laNode('p', 'Nenhuma live cadastrada. Adicione a live que esta organização monitora para criar contas restritas (até 2 por live).'));
        }
        for (const live of lives) {
            body.appendChild(await renderLiveAssistantCard(live.username));
        }
        body.appendChild(renderAddLiveForm(async () => {
            await loadLiveAssistants();
            try { await loadAllowedLiveChoices(); } catch (_) { /* datalist de autocomplete é opcional */ }
        }));
    } catch (error) {
        body.replaceChildren(laNode('p', error.message));
    }
}

// Formulário do dono: adiciona uma live à allowlist da organização.
function renderAddLiveForm(onDone) {
    const form = laNode('form');
    form.className = 'live-assistant-form';
    const input = laNode('input');
    input.placeholder = 'Live da organização (username TikTok)';
    input.required = true;
    const submitBtn = laNode('button', 'Adicionar live');
    submitBtn.type = 'submit';
    submitBtn.className = 'small-btn';
    const status = laNode('p');
    status.className = 'live-add-status';
    form.appendChild(input);
    form.appendChild(submitBtn);
    form.appendChild(status);
    form.addEventListener('submit', async event => {
        event.preventDefault();
        submitBtn.disabled = true;
        try {
            await laApi('/api/org/allowed-lives', {
                method: 'POST',
                headers: { 'Content-Type': 'application/json' },
                body: JSON.stringify({ username: input.value.trim(), active: true }),
            });
            await onDone();
        } catch (error) {
            status.textContent = error.message;
            submitBtn.disabled = false;
        }
    });
    return form;
}

async function renderLiveAssistantCard(username) {
    const card = laNode('div');
    card.className = 'live-assistant-card';
    const status = laNode('p');
    status.className = 'live-assistant-status';
    const head = laNode('div');
    head.className = 'live-assistant-head';
    head.appendChild(laNode('h4', 'Live @' + username));
    const removeLiveBtn = laNode('button', 'Remover live');
    removeLiveBtn.type = 'button';
    removeLiveBtn.className = 'small-btn secondary-btn';
    removeLiveBtn.addEventListener('click', async () => {
        if (!window.confirm('Remover a live @' + username + ' da organização? O monitoramento dela será parado e as contas restritas desta live perderão o acesso.')) return;
        try {
            await laApi('/api/org/allowed-lives', {
                method: 'POST',
                headers: { 'Content-Type': 'application/json' },
                body: JSON.stringify({ username: username, active: false }),
            });
            await loadLiveAssistants();
            try { await loadAllowedLiveChoices(); } catch (_) { /* datalist de autocomplete é opcional */ }
        } catch (error) {
            status.textContent = error.message;
        }
    });
    head.appendChild(removeLiveBtn);
    card.appendChild(head);
    const list = laNode('div');
    card.appendChild(list);
    card.appendChild(status);

    async function refresh() {
        const data = await laApi('/api/lives/assistants?live=' + encodeURIComponent(username));
        const assistants = data.assistants || [];
        list.replaceChildren();
        if (!assistants.length) list.appendChild(laNode('p', 'Nenhuma conta restrita nesta live.'));
        for (const assistant of assistants) {
            const row = laNode('div');
            row.className = 'live-assistant-row';
            row.appendChild(laNode('span', (assistant.displayName || assistant.email) + ' · ' + assistant.email));
            const resetBtn = laNode('button', 'Redefinir senha');
            resetBtn.type = 'button';
            resetBtn.className = 'small-btn secondary-btn';
            resetBtn.addEventListener('click', async () => {
                const password = window.prompt('Nova senha para ' + assistant.email + ' (mínimo 12 caracteres):');
                if (!password) return;
                try {
                    await laApi('/api/lives/assistants/password', {
                        method: 'POST',
                        headers: { 'Content-Type': 'application/json' },
                        body: JSON.stringify({ userId: assistant.userId, password }),
                    });
                    status.textContent = 'Senha redefinida — a conta foi desconectada de todas as sessões.';
                } catch (error) {
                    status.textContent = error.message;
                }
            });
            row.appendChild(resetBtn);
            const removeBtn = laNode('button', 'Remover');
            removeBtn.type = 'button';
            removeBtn.className = 'small-btn';
            removeBtn.addEventListener('click', async () => {
                if (!window.confirm('Remover a conta restrita ' + assistant.email + '? O slot da live será liberado.')) return;
                try {
                    await laApi('/api/lives/assistants/delete', {
                        method: 'POST',
                        headers: { 'Content-Type': 'application/json' },
                        body: JSON.stringify({ userId: assistant.userId }),
                    });
                    await refresh();
                } catch (error) {
                    status.textContent = error.message;
                }
            });
            row.appendChild(removeBtn);
            list.appendChild(row);
        }
        status.textContent = assistants.length + ' de 2 contas utilizadas.'
            + (assistants.length >= 2 ? ' Limite atingido.' : '');
        if (assistants.length >= 2) return;
        const form = laNode('form');
        form.className = 'live-assistant-form';
        const nameInput = laNode('input');
        nameInput.placeholder = 'Nome';
        nameInput.required = true;
        const emailInput = laNode('input');
        emailInput.type = 'email';
        emailInput.placeholder = 'E-mail';
        emailInput.required = true;
        const passwordInput = laNode('input');
        passwordInput.type = 'password';
        passwordInput.placeholder = 'Senha (mín. 12)';
        passwordInput.required = true;
        passwordInput.minLength = 12;
        const submitBtn = laNode('button', 'Criar conta');
        submitBtn.type = 'submit';
        submitBtn.className = 'small-btn';
        form.appendChild(nameInput);
        form.appendChild(emailInput);
        form.appendChild(passwordInput);
        form.appendChild(submitBtn);
        form.addEventListener('submit', async event => {
            event.preventDefault();
            submitBtn.disabled = true;
            try {
                await laApi('/api/lives/assistants', {
                    method: 'POST',
                    headers: { 'Content-Type': 'application/json' },
                    body: JSON.stringify({
                        live: username,
                        displayName: nameInput.value.trim(),
                        email: emailInput.value.trim(),
                        password: passwordInput.value,
                    }),
                });
                await refresh();
            } catch (error) {
                status.textContent = error.message;
            } finally {
                submitBtn.disabled = false;
            }
        });
        card.appendChild(form);
    }

    try {
        await refresh();
    } catch (error) {
        status.textContent = error.message;
    }
    return card;
}

if (adminUsersRefreshBtn) {
    adminUsersRefreshBtn.addEventListener('click', loadAdminUsers);
}
if (createSubscriberBtn) {
    createSubscriberBtn.addEventListener('click', createAdminUser);
}
if (logoutBtn) {
    logoutBtn.addEventListener('click', () => window.TLMAuth.signOut());
}
if (adminPageBtn) {
    adminPageBtn.addEventListener('click', () => {
        window.location.href = '/admin.html';
    });
}

// --- Administração: lives e horários ---

// Formata data/hora para as tabelas de administração.
function formatAdminTime(value) {
    if (!value) return '—';
    const date = new Date(value);
    if (isNaN(date.getTime())) return value;
    return date.toLocaleString('pt-BR', { day: '2-digit', month: '2-digit', hour: '2-digit', minute: '2-digit' });
}

// Calcula e formata a duração entre início e fim de uma live.
function formatAdminDuration(startedAt, endedAt) {
    const start = new Date(startedAt).getTime();
    const end = new Date(endedAt).getTime();
    if (isNaN(start) || isNaN(end) || end < start) return '—';
    const minutes = Math.round((end - start) / 60000);
    const hours = Math.floor(minutes / 60);
    const rest = minutes % 60;
    if (hours === 0) return `${rest}min`;
    return `${hours}h ${rest}min`;
}

// Renderiza a tabela de lives registradas na administração.
function renderAdminLives(lives) {
    if (!adminLivesTableBody) return;
    adminLivesTableBody.innerHTML = '';
    if (!lives || lives.length === 0) {
        const tr = document.createElement('tr');
        tr.innerHTML = '<td colspan="7" style="text-align:center; opacity:0.6;">Nenhuma live registrada</td>';
        adminLivesTableBody.appendChild(tr);
        return;
    }
    lives.forEach(live => {
        const tr = document.createElement('tr');
        tr.innerHTML = `
            <td data-label="Live">${escapeHtml(live.name || '—')}</td>
            <td data-label="Dia">${escapeHtml(live.day || '—')}</td>
            <td data-label="Início">${formatAdminTime(live.startedAt)}</td>
            <td data-label="Fim">${formatAdminTime(live.endedAt)}</td>
            <td data-label="Duração">${formatAdminDuration(live.startedAt, live.endedAt)}</td>
            <td data-label="Eventos">${live.events ?? 0}</td>
            <td data-label="Ações"><button class="small-btn" type="button" style="border-color: var(--pink);">Deletar</button></td>
        `;
        tr.querySelector('button').addEventListener('click', () => deleteAdminLive(live));
        adminLivesTableBody.appendChild(tr);
    });
}

// Busca e renderiza as lives da administração conforme o limite.
async function loadAdminLives() {
    if (!adminLivesTableBody) return;
    try {
        const response = await fetch(`/api/admin/lives?limit=${adminLivesLimit}`);
        if (!response.ok) {
            throw new Error(`status ${response.status}`);
        }
        const data = await response.json();
        const lives = data.lives || [];
        renderAdminLives(lives);
        if (adminLivesMoreBtn) {
            adminLivesMoreBtn.style.display = lives.length >= adminLivesLimit ? 'inline-block' : 'none';
        }
    } catch (error) {
        console.error('[Frontend] Falha ao carregar lives da administração:', error);
        if (adminLivesTableBody) {
            adminLivesTableBody.innerHTML = '';
            const tr = document.createElement('tr');
            tr.innerHTML = '<td colspan="7" style="text-align:center; opacity:0.6;">Não foi possível carregar as lives</td>';
            adminLivesTableBody.appendChild(tr);
        }
    }
}

if (adminLivesRefreshBtn) {
    adminLivesRefreshBtn.addEventListener('click', () => {
        adminLivesLimit = 100;
        loadAdminLives();
    });
}

// Formata o dia da sessão (YYYY-MM-DD) em pt-BR sem passar por Date(), para
// não deslocar o dia por fuso horário.
function formatAdminDay(day) {
    const match = /^(\d{4})-(\d{2})-(\d{2})$/.exec(String(day || ''));
    return match ? `${match[3]}/${match[2]}/${match[1]}` : (day || '—');
}

// Abre o modal de confirmação de exclusão de uma live.
function openDeleteLiveModal(live) {
    deleteLivePending = live;
    deleteLiveModalMessage.textContent = `Deletar os dados da live "${live.name}" do dia ${formatAdminDay(live.day)}? Essa ação não pode ser desfeita.`;
    deleteLiveModalBackdrop.classList.add('is-open');
    deleteLiveModalBackdrop.setAttribute('aria-hidden', 'false');
}

// Fecha o modal de exclusão de live.
function closeDeleteLiveModal() {
    deleteLivePending = null;
    deleteLiveModalBackdrop.classList.remove('is-open');
    deleteLiveModalBackdrop.setAttribute('aria-hidden', 'true');
}

// Inicia a exclusão de uma live (abre confirmação).
function deleteAdminLive(live) {
    if (!live || !live.id || !live.name || live.name === '—') return;
    openDeleteLiveModal(live);
}

if (deleteLiveModalConfirmBtn) {
    deleteLiveModalConfirmBtn.addEventListener('click', async () => {
        const live = deleteLivePending;
        if (!live || !live.id) return;
        closeDeleteLiveModal();
        try {
            // O id seleciona a sessão; live e day são a trava de segurança do
            // backend (409 se não baterem com a sessão).
            const params = new URLSearchParams({ id: live.id, live: live.name, day: live.day || '' });
            const response = await fetch('/api/admin/lives/session/delete?' + params.toString(), { method: 'POST' });
            if (!response.ok) {
                throw new Error(`status ${response.status}`);
            }
            loadAdminLives();
        } catch (error) {
            console.error('[Frontend] Falha ao deletar live:', error);
            alert('Não foi possível deletar a live.');
        }
    });
}

if (deleteLiveModalCancelBtn) {
    deleteLiveModalCancelBtn.addEventListener('click', closeDeleteLiveModal);
}

if (deleteLiveModalCloseBtn) {
    deleteLiveModalCloseBtn.addEventListener('click', closeDeleteLiveModal);
}

if (deleteLiveModalBackdrop) {
    deleteLiveModalBackdrop.addEventListener('click', event => {
        if (event.target === deleteLiveModalBackdrop) {
            closeDeleteLiveModal();
        }
    });
}

if (adminLivesMoreBtn) {
    adminLivesMoreBtn.addEventListener('click', () => {
        adminLivesLimit += 100;
        loadAdminLives();
    });
}

// Inicializa a aplicação (auth, estado inicial, SSE e admin).
async function bootstrap() {
    const user = await window.TLMAuth.requireSession();
    if (!user) return;
    window.fetch = (input, init) => window.TLMAuth.authFetch(input, init);
    setupAuthUI(user);
    document.documentElement.classList.toggle("read-only", !user.canManageOrg && !user.platformAdmin);
    // Modo assistente de live: conta restrita vinculada a uma única live
    // (somente leitura + marcar como respondido).
    const isLiveAssistant = !!(user && user.isLiveAssistant);
    document.documentElement.classList.toggle("live-assistant", isLiveAssistant);
    if (isLiveAssistant) showLiveAssistantBanner(window.TLMAuth.getLiveScope());
    // A allowlist da organização é do dono; o assistente não a lê (403 no
    // gate) e anexam a própria live sem precisar do datalist.
    if (!isLiveAssistant) await loadAllowedLiveChoices();

    renderTargetGifts();

    await loadInitialState();
    setupEventStream();
    if (window.TLMAuth.canManageOrg()) {
        loadAdminLives();
        if (user.orgId && user.orgId !== 'default') loadLiveAssistants();
    }
    if (window.TLMAuth.isAdmin()) {
        loadAdminUsers();
    }
}

void bootstrap();

// ============================================================
// Selects pesquisáveis: transforma todos os <select> da página
// em combobox (campo de texto + lista filtrável) para o usuário
// poder digitar e achar o que procura.
// O <select> original permanece no DOM (escondido), então todo o
// código existente que lê/escreve select.value continua valendo.
// ============================================================
const searchableSelectWidgets = [];

// Transforma todos os <select> da página em comboboxes pesquisáveis.
function initSearchableSelects() {
    document.querySelectorAll('select').forEach(select => {
        if (select.dataset.ssWrapped) return;
        select.dataset.ssWrapped = '1';

        // Wrapper + input visível no lugar do select. As classes do select
        // (setup-select / small) são copiadas para reaproveitar o estilo.
        const wrap = document.createElement('div');
        wrap.className = 'ss-wrap';
        select.parentNode.insertBefore(wrap, select);
        select.style.display = 'none';
        wrap.appendChild(select);

        const input = document.createElement('input');
        input.type = 'text';
        input.className = `${select.className} ss-input`.trim();
        input.autocomplete = 'off';
        input.spellcheck = false;

        const menu = document.createElement('div');
        menu.className = 'ss-menu';
        menu.hidden = true;

        wrap.appendChild(input);
        wrap.appendChild(menu);

        const state = { open: false, active: -1 };
        const widget = {
            select,
            input,
            lastValue: select.value,
            sync() { if (document.activeElement !== input) syncInput(); }
        };

        // Retorna as linhas de opção visíveis no menu.
        const visibleRows = () => Array.from(menu.querySelectorAll('.ss-option'));

        // Retorna a <option> atualmente selecionada no select original.
        function currentOption() {
            for (const o of select.options) {
                if (o.value === select.value) return o;
            }
            return null;
        }

        // Mantém o texto do input em sincronia com o valor atual do select.
        // Sincroniza o texto do input com o valor selecionado no select.
        function syncInput() {
            const chosen = currentOption();
            if (chosen && select.value !== '') {
                input.value = chosen.textContent.trim();
            } else {
                input.value = '';
                input.placeholder = chosen ? chosen.textContent.trim() : '';
            }
        }

        // Reconstrói a lista, filtrando pelo texto digitado (busca tanto no
        // rótulo quanto no value, ex.: "soccer" acha "Futebol (Soccer)").
        // Reconstrói a lista de opções filtrando pelo texto digitado.
        function rebuildMenu() {
            menu.innerHTML = '';
            const query = input.value.trim().toLowerCase();
            let count = 0;
            for (const o of select.options) {
                if (o.disabled) continue;
                const label = o.textContent.trim();
                if (query && !label.toLowerCase().includes(query) &&
                    !o.value.toLowerCase().includes(query)) continue;
                const row = document.createElement('div');
                row.className = 'ss-option' + (o.value === select.value ? ' ss-selected' : '');
                row.textContent = label;
                row.dataset.value = o.value;
                row.addEventListener('mousedown', e => {
                    e.preventDefault(); // evita o blur antes da seleção
                    choose(o.value);
                });
                menu.appendChild(row);
                count++;
            }
            if (count === 0) {
                const empty = document.createElement('div');
                empty.className = 'ss-no-results';
                empty.textContent = 'Nenhum resultado';
                menu.appendChild(empty);
            }
            const rows = visibleRows();
            let idx = rows.findIndex(r => r.classList.contains('ss-selected'));
            setActive(query || idx < 0 ? 0 : idx);
        }

        // Define e destaca a opção ativa na navegação por teclado.
        function setActive(i) {
            const rows = visibleRows();
            state.active = rows.length ? Math.min(Math.max(i, 0), rows.length - 1) : -1;
            rows.forEach((r, idx) => r.classList.toggle('ss-active', idx === state.active));
            const activeRow = rows[state.active];
            if (activeRow) activeRow.scrollIntoView({ block: 'nearest' });
        }

        // Abre a lista de opções.
        function openMenu() {
            state.open = true;
            menu.hidden = false;
            // Se o texto é exatamente o rótulo selecionado (abertura por
            // clique/foco), limpa para mostrar todas as opções de novo.
            const chosen = currentOption();
            if (chosen && input.value.trim() === chosen.textContent.trim()) {
                input.value = '';
            }
            rebuildMenu();
            input.focus();
        }

        // Fecha a lista de opções e restaura o texto selecionado.
        function closeMenu() {
            state.open = false;
            menu.hidden = true;
            syncInput(); // devolve o texto ao valor selecionado
        }

        // Seleciona uma opção no select original e atualiza o input.
        function choose(value) {
            select.value = value;
            widget.lastValue = value;
            syncInput();
            state.open = false;
            menu.hidden = true;
        }

        input.addEventListener('focus', openMenu);
        input.addEventListener('click', () => { if (!state.open) openMenu(); });
        input.addEventListener('input', () => {
            if (!state.open) { state.open = true; menu.hidden = false; }
            rebuildMenu();
        });
        input.addEventListener('blur', closeMenu);
        input.addEventListener('keydown', e => {
            if (e.key === 'ArrowDown') {
                e.preventDefault();
                if (!state.open) openMenu(); else setActive(state.active + 1);
            } else if (e.key === 'ArrowUp') {
                e.preventDefault();
                if (!state.open) openMenu(); else setActive(state.active - 1);
            } else if (e.key === 'Enter') {
                e.preventDefault();
                const rows = visibleRows();
                const row = rows[state.active] || rows[0];
                if (row) choose(row.dataset.value);
            } else if (e.key === 'Escape') {
                e.stopPropagation();
                closeMenu();
            } else if (e.key === 'Tab') {
                closeMenu();
            }
        });

        // As opções mudam por fora (innerHTML reescrito etc.) → reflete na lista.
        new MutationObserver(() => {
            if (state.open) rebuildMenu();
        }).observe(select, { childList: true });

        searchableSelectWidgets.push(widget);
        syncInput();
    });

    // O código do programa muda select.value sem disparar evento
    // (ex.: setSelectValue) → polling leve para manter o campo em sync.
    setInterval(() => {
        for (const w of searchableSelectWidgets) {
            if (w.select.value !== w.lastValue) {
                w.lastValue = w.select.value;
                w.sync();
            }
        }
    }, 400);
}

initSearchableSelects();

async function loadAllowedLiveChoices() {
 const response = await fetch('/api/org/allowed-lives');
 if (!response.ok) return;
 const data=await response.json();
 // Idempotente: o dono pode re-gerenciar a allowlist na seção "Contas da
 // live" (adicionar/remover) sem recarregar a página; reaproveita o
 // datalist existente em vez de acumular cópias com o mesmo id.
 let choices=document.getElementById('authorizedLives');
 if (!choices){choices=document.createElement('datalist');choices.id='authorizedLives';document.body.appendChild(choices);}
 choices.replaceChildren();
 (data.lives||[]).filter(l=>l.active).forEach(l=>{const option=document.createElement('option');option.value=l.username;choices.appendChild(option)});
 usernameInput.setAttribute('list','authorizedLives');
}

// ===== Sorteio ao Vivo =====
// Estado espelha o backend (Monitor da live): coleta por palavra-chave no
// chat + entradas manuais; vencedores saem da caixa a cada sorteio.
const sorteioKeywordInput = document.getElementById('sorteioKeywordInput');
const sorteioAudienceSelect = document.getElementById('sorteioAudienceSelect');
const sorteioDiamondsInput = document.getElementById('sorteioDiamondsInput');
const sorteioSaveKeywordBtn = document.getElementById('sorteioSaveKeywordBtn');
const sorteioToggleBtn = document.getElementById('sorteioToggleBtn');
const sorteioAddInput = document.getElementById('sorteioAddInput');
const sorteioAddBtn = document.getElementById('sorteioAddBtn');
const sorteioWinnersInput = document.getElementById('sorteioWinnersInput');
const sorteioDrawBtn = document.getElementById('sorteioDrawBtn');
const sorteioResetBtn = document.getElementById('sorteioResetBtn');
const sorteioStatus = document.getElementById('sorteioStatus');
const sorteioParticipantsCount = document.getElementById('sorteioParticipantsCount');
const sorteioParticipantsList = document.getElementById('sorteioParticipantsList');
const sorteioWinnersList = document.getElementById('sorteioWinnersList');
const sorteioCopyBtn = document.getElementById('sorteioCopyBtn');
const sorteioLiveLabel = document.getElementById('sorteioLiveLabel');

let sorteioState = { active: false, keyword: '', audience: 'all', diamondsPerTicket: 0, totalTickets: 0, live: '', participants: [], winners: [] };
let sorteioStatusTimer = null;

// ?live= da live fixada (string vazia deixa o servidor resolver).
function sorteioQuery() {
    return sorteioLivePin ? '?live=' + encodeURIComponent(sorteioLivePin) : '';
}

const SORTEIO_MEDALS = ['🥇', '🥈', '🥉'];

function showSorteioStatus(message, isError) {
    if (!sorteioStatus) return;
    sorteioStatus.textContent = message;
    sorteioStatus.classList.toggle('error', Boolean(isError));
    sorteioStatus.hidden = !message;
    if (sorteioStatusTimer) clearTimeout(sorteioStatusTimer);
    if (message && !isError) {
        sorteioStatusTimer = setTimeout(() => { sorteioStatus.hidden = true; }, 4000);
    }
}

// Pinta o painel com o estado atual (REST ou eventos SSE).
function renderSorteio() {
    if (!sorteioParticipantsList) return;
    if (sorteioToggleBtn) {
        sorteioToggleBtn.textContent = sorteioState.active ? 'Encerrar coleta' : 'Iniciar coleta';
        sorteioToggleBtn.classList.toggle('active', sorteioState.active);
    }
    if (sorteioKeywordInput && document.activeElement !== sorteioKeywordInput) {
        sorteioKeywordInput.value = sorteioState.keyword || '';
    }
    if (sorteioAudienceSelect && document.activeElement !== sorteioAudienceSelect) {
        sorteioAudienceSelect.value = sorteioState.audience || 'all';
    }
    if (sorteioDiamondsInput && document.activeElement !== sorteioDiamondsInput) {
        sorteioDiamondsInput.value = String(Number(sorteioState.diamondsPerTicket) || 0);
    }
    if (sorteioLiveLabel) {
        sorteioLiveLabel.textContent = sorteioState.live ? `· @${sorteioState.live}` : '';
    }
    if (sorteioParticipantsCount) {
        const count = sorteioState.participants.length;
        const totalTickets = sorteioState.participants.reduce((acc, p) => acc + Math.max(1, Number(p.tickets) || 1), 0);
        sorteioParticipantsCount.textContent = totalTickets > count ? `${count} · ${totalTickets} bilhetes` : String(count);
    }
    if (sorteioDrawBtn) {
        sorteioDrawBtn.disabled = sorteioState.participants.length === 0;
    }

    sorteioParticipantsList.innerHTML = '';
    if (!sorteioState.participants.length) {
        const empty = document.createElement('div');
        empty.className = 'sorteio-empty';
        empty.textContent = 'Ninguém na caixa ainda — ligue a coleta e peça a palavra-chave no chat.';
        sorteioParticipantsList.appendChild(empty);
    }
    for (const participant of sorteioState.participants) {
        const row = document.createElement('div');
        row.className = 'sorteio-participant';

        const name = document.createElement('span');
        name.className = 'sorteio-participant-name';
        name.textContent = participant.nickname || participant.uniqueId;
        name.title = participant.uniqueId || participant.nickname;
        row.appendChild(name);

        if (participant.manual) {
            const tag = document.createElement('span');
            tag.className = 'sorteio-participant-tag';
            tag.textContent = 'manual';
            row.appendChild(tag);
        }
        const tickets = Math.max(1, Number(participant.tickets) || 1);
        if (tickets > 1) {
            const ticketBadge = document.createElement('span');
            ticketBadge.className = 'sorteio-participant-tag';
            ticketBadge.textContent = `🎟️ x${tickets}`;
            ticketBadge.title = participant.diamonds ? `${participant.diamonds} 💎 enviados na sessão` : `${tickets} chances`;
            row.appendChild(ticketBadge);
        }

        const remove = document.createElement('button');
        remove.type = 'button';
        remove.className = 'sorteio-remove-btn';
        remove.textContent = '×';
        remove.title = 'Remover da caixa';
        remove.setAttribute('aria-label', `Remover ${participant.nickname || participant.uniqueId}`);
        remove.addEventListener('click', () => removeSorteioParticipant(participant.uniqueId));
        row.appendChild(remove);

        sorteioParticipantsList.appendChild(row);
    }

    sorteioWinnersList.innerHTML = '';
    if (sorteioCopyBtn) sorteioCopyBtn.hidden = sorteioState.winners.length === 0;
    if (!sorteioState.winners.length) {
        const empty = document.createElement('div');
        empty.className = 'sorteio-empty';
        empty.textContent = 'Sem sorteio ainda.';
        sorteioWinnersList.appendChild(empty);
    }
    for (const [index, winner] of sorteioState.winners.entries()) {
        const row = document.createElement('div');
        row.className = 'sorteio-winner';

        const medal = document.createElement('span');
        medal.className = 'sorteio-winner-medal';
        medal.textContent = SORTEIO_MEDALS[index] || `${index + 1}.`;
        row.appendChild(medal);

        const name = document.createElement('span');
        name.className = 'sorteio-participant-name';
        name.textContent = winner.nickname || winner.uniqueId;
        row.appendChild(name);

        sorteioWinnersList.appendChild(row);
    }
}

// GET /api/sorteio: estado completo (participantes, vencedores, keyword).
async function loadSorteio() {
    if (!sorteioParticipantsList) return;
    try {
        const response = await fetch('/api/sorteio' + sorteioQuery());
        if (!response.ok) {
            if (response.status === 409) {
                sorteioState = { active: false, keyword: '', participants: [], winners: [] };
                renderSorteio();
                showSorteioStatus('Conecte-se a uma live para usar o sorteio.');
            }
            return;
        }
        sorteioState = {
            active: false,
            keyword: '',
            participants: [],
            winners: [],
            ...await response.json()
        };
        renderSorteio();
    } catch (error) {
        console.error('[Frontend] Falha ao carregar sorteio:', error);
    }
}

// Salva a palavra-chave e regras do sorteio nas settings da org.
async function saveSorteioKeyword() {
    if (!sorteioKeywordInput) return;
    const keyword = sorteioKeywordInput.value.trim();
    if (keyword.length > 40) {
        showSorteioStatus('A palavra-chave deve ter no máximo 40 caracteres.', true);
        return;
    }
    const audience = sorteioAudienceSelect ? sorteioAudienceSelect.value : 'all';
    const diamondsPerTicket = Math.max(0, Math.min(100000, parseInt(sorteioDiamondsInput?.value, 10) || 0));
    if (sorteioDiamondsInput) sorteioDiamondsInput.value = String(diamondsPerTicket);
    try {
        const response = await fetch('/api/settings');
        if (!response.ok) {
            showSorteioStatus('Não foi possível ler as configurações.', true);
            return;
        }
        const settings = await response.json();
        if (!settings || typeof settings !== 'object' || !('moderationEnabled' in settings)) {
            showSorteioStatus('Configurações indisponíveis — regras não salvas.', true);
            return;
        }
        const res = await fetch('/api/settings', {
            method: 'POST',
            headers: { 'Content-Type': 'application/json' },
            body: JSON.stringify({
                ...settings,
                sorteioKeyword: keyword,
                sorteioAudience: audience,
                sorteioDiamondsPerTicket: diamondsPerTicket
            })
        });
        if (!res.ok) {
            showSorteioStatus('Não foi possível salvar as regras do sorteio.', true);
            return;
        }
        sorteioState.keyword = keyword;
        sorteioState.audience = audience;
        sorteioState.diamondsPerTicket = diamondsPerTicket;
        loadSorteio();
        showSorteioStatus(keyword ? `Regras salvas (palavra: "${keyword}")` : 'Regras do sorteio atualizadas.');
    } catch (error) {
        console.error('[Frontend] Erro ao salvar regras do sorteio:', error);
        showSorteioStatus('Erro ao salvar as regras do sorteio.', true);
    }
}

// Liga/desliga a coleta automática pelo chat.
async function toggleSorteioCollection() {
    const starting = !sorteioState.active;
    const path = (sorteioState.active ? '/api/sorteio/stop' : '/api/sorteio/start') + sorteioQuery();
    const startBody = starting ? JSON.stringify({
        keyword: sorteioKeywordInput ? sorteioKeywordInput.value.trim() : undefined,
        audience: sorteioAudienceSelect ? sorteioAudienceSelect.value : undefined,
        diamondsPerTicket: sorteioDiamondsInput ? Math.max(0, parseInt(sorteioDiamondsInput.value, 10) || 0) : undefined
    }) : undefined;
    try {
        const response = await fetch(path, {
            method: 'POST',
            headers: { 'Content-Type': 'application/json' },
            body: startBody
        });
        const payload = await response.json().catch(() => ({}));
        if (!response.ok) {
            showSorteioStatus(payload.error || 'Não foi possível mudar a coleta.', true);
            return;
        }
        applySorteioStateView(payload);
    } catch (error) {
        console.error('[Frontend] Erro no toggle da coleta:', error);
        showSorteioStatus('Erro ao mudar a coleta.', true);
    }
}

// Adiciona um participante digitado manualmente.
async function addSorteioParticipant() {
    if (!sorteioAddInput) return;
    const nickname = sorteioAddInput.value.trim();
    if (!nickname) return;
    try {
        const response = await fetch('/api/sorteio/participants' + sorteioQuery(), {
            method: 'POST',
            headers: { 'Content-Type': 'application/json' },
            body: JSON.stringify({ nickname })
        });
        const payload = await response.json().catch(() => ({}));
        if (!response.ok) {
            showSorteioStatus(payload.error || 'Não foi possível adicionar o participante.', true);
            return;
        }
        sorteioAddInput.value = '';
        applySorteioStateView(payload.state);
        if (!payload.added) showSorteioStatus(`${nickname} já está na caixa.`);
    } catch (error) {
        console.error('[Frontend] Erro ao adicionar participante:', error);
        showSorteioStatus('Erro ao adicionar participante.', true);
    }
}

// Remove um participante da caixa.
async function removeSorteioParticipant(uniqueId) {
    try {
        const response = await fetch('/api/sorteio/participants/remove' + sorteioQuery(), {
            method: 'POST',
            headers: { 'Content-Type': 'application/json' },
            body: JSON.stringify({ uniqueId })
        });
        const payload = await response.json().catch(() => ({}));
        if (!response.ok) {
            showSorteioStatus(payload.error || 'Não foi possível remover o participante.', true);
            return;
        }
        applySorteioStateView(payload.state);
    } catch (error) {
        console.error('[Frontend] Erro ao remover participante:', error);
        showSorteioStatus('Erro ao remover participante.', true);
    }
}

// Sorteia N vencedores distintos; vencedores saem da caixa.
async function drawSorteio() {
    if (!sorteioDrawBtn || sorteioDrawBtn.disabled) return;
    const count = Math.min(Math.max(parseInt(sorteioWinnersInput.value, 10) || 1, 1), 50);
    sorteioWinnersInput.value = String(count);
    sorteioDrawBtn.disabled = true;
    sorteioDrawBtn.classList.add('sorteio-drawing');
    try {
        const response = await fetch('/api/sorteio/draw' + sorteioQuery(), {
            method: 'POST',
            headers: { 'Content-Type': 'application/json' },
            body: JSON.stringify({ count })
        });
        const payload = await response.json().catch(() => ({}));
        if (!response.ok) {
            showSorteioStatus(payload.error || 'Não foi possível sortear.', true);
            return;
        }
        applySorteioStateView(payload.state);
        const flash = sorteioWinnersList && payload.winners && payload.winners.length;
        if (flash) {
            sorteioWinnersList.classList.add('sorteio-winners-flash');
            setTimeout(() => sorteioWinnersList && sorteioWinnersList.classList.remove('sorteio-winners-flash'), 600);
        }
        showSorteioStatus(`🎲 ${payload.winners.length} vencedor(es) sorteado(s)!`);
    } catch (error) {
        console.error('[Frontend] Erro ao sortear:', error);
        showSorteioStatus('Erro ao sortear.', true);
    } finally {
        sorteioDrawBtn.classList.remove('sorteio-drawing');
        renderSorteio();
    }
}

// Limpa participantes e o último resultado.
async function resetSorteio() {
    try {
        const response = await fetch('/api/sorteio/reset' + sorteioQuery(), { method: 'POST', headers: { 'Content-Type': 'application/json' } });
        const payload = await response.json().catch(() => ({}));
        if (!response.ok) {
            showSorteioStatus(payload.error || 'Não foi possível limpar.', true);
            return;
        }
        applySorteioStateView(payload);
        showSorteioStatus('Caixa e resultado limpos.');
    } catch (error) {
        console.error('[Frontend] Erro ao limpar sorteio:', error);
        showSorteioStatus('Erro ao limpar.', true);
    }
}

// Copia os vencedores (um por linha) para a área de transferência.
async function copySorteioWinners() {
    const lines = sorteioState.winners.map((w, i) => `${SORTEIO_MEDALS[i] || `${i + 1}.`} ${w.nickname || w.uniqueId}`);
    const text = lines.join('\n');
    if (!text) return;
    try {
        if (navigator.clipboard && window.isSecureContext) {
            await navigator.clipboard.writeText(text);
        } else {
            const area = document.createElement('textarea');
            area.value = text;
            area.style.position = 'fixed';
            area.style.opacity = '0';
            document.body.appendChild(area);
            area.select();
            document.execCommand('copy');
            area.remove();
        }
        showSorteioStatus('Vencedores copiados.');
    } catch (error) {
        console.error('[Frontend] Erro ao copiar vencedores:', error);
        showSorteioStatus('Erro ao copiar.', true);
    }
}

// Normaliza o payload da REST ({active, keyword?, live?, participants, winners}).
function applySorteioStateView(payload) {
    if (!payload) return;
    sorteioState = {
        active: Boolean(payload.active),
        keyword: payload.keyword !== undefined ? (payload.keyword || '') : sorteioState.keyword,
        audience: payload.audience !== undefined ? (payload.audience || 'all') : (sorteioState.audience || 'all'),
        diamondsPerTicket: payload.diamondsPerTicket !== undefined ? (Number(payload.diamondsPerTicket) || 0) : (sorteioState.diamondsPerTicket || 0),
        totalTickets: Number(payload.totalTickets) || 0,
        live: payload.live !== undefined ? (payload.live || '') : sorteioState.live,
        participants: payload.participants || [],
        winners: payload.winners || []
    };
    renderSorteio();
}

// --- Eventos SSE do sorteio ---

function handleSorteioStateEvent(data) {
    // start/stop/reset: snapshot com active + lista completa de participantes.
    sorteioState.active = Boolean(data.active);
    if (Array.isArray(data.participants)) {
        sorteioState.participants = data.participants;
    }
    if (data.totalTickets !== undefined) {
        sorteioState.totalTickets = Number(data.totalTickets) || 0;
    }
    renderSorteio();
}

function handleSorteioParticipantEvent(data) {
    if (!data || !data.uniqueId) return;
    if (sorteioState.participants.some(p => (p.uniqueId || '').toLowerCase() === data.uniqueId.toLowerCase())) {
        return;
    }
    sorteioState.participants.push({
        uniqueId: data.uniqueId,
        nickname: data.nickname || data.uniqueId,
        manual: Boolean(data.manual),
        isFollower: Boolean(data.isFollower),
        diamonds: Number(data.diamonds) || 0,
        tickets: Math.max(1, Number(data.tickets) || 1)
    });
    renderSorteio();
}

function handleSorteioResultEvent(data) {
    if (!Array.isArray(data.winners)) return;
    sorteioState.winners = data.winners;
    // O backend remove os vencedores da caixa; revalida com o estado completo
    // em segundo plano (o evento não traz a lista restante).
    loadSorteio();
    if (sorteioWinnersList && data.winners.length) {
        sorteioWinnersList.classList.add('sorteio-winners-flash');
        setTimeout(() => sorteioWinnersList && sorteioWinnersList.classList.remove('sorteio-winners-flash'), 600);
    }
    renderSorteio();
}

if (sorteioSaveKeywordBtn) sorteioSaveKeywordBtn.addEventListener('click', saveSorteioKeyword);
if (sorteioKeywordInput) sorteioKeywordInput.addEventListener('keydown', event => {
    if (event.key === 'Enter') {
        event.preventDefault();
        saveSorteioKeyword();
    }
});
if (sorteioToggleBtn) sorteioToggleBtn.addEventListener('click', toggleSorteioCollection);
if (sorteioAddBtn) sorteioAddBtn.addEventListener('click', addSorteioParticipant);
if (sorteioAddInput) sorteioAddInput.addEventListener('keydown', event => {
    if (event.key === 'Enter') {
        event.preventDefault();
        addSorteioParticipant();
    }
});
if (sorteioDrawBtn) sorteioDrawBtn.addEventListener('click', drawSorteio);
if (sorteioResetBtn) sorteioResetBtn.addEventListener('click', resetSorteio);
if (sorteioCopyBtn) sorteioCopyBtn.addEventListener('click', copySorteioWinners);

// ===== Enquete ao Vivo =====
// O operador define palavras-alvo (mínimo 2); quem comentar exatamente uma
// palavra vota nela — o primeiro comentário vale e o voto não muda depois.
// O estado espelha o Monitor da live (backend), como o Sorteio.
const enqueteToggleBtn = document.getElementById('enqueteToggleBtn');
const enqueteResetBtn = document.getElementById('enqueteResetBtn');
const enqueteDurationSelect = document.getElementById('enqueteDurationSelect');
const enqueteTimerBadge = document.getElementById('enqueteTimerBadge');
const enqueteQuestionInput = document.getElementById('enqueteQuestionInput');
const enqueteWordInput = document.getElementById('enqueteWordInput');
const enqueteAddWordBtn = document.getElementById('enqueteAddWordBtn');
const enqueteWords = document.getElementById('enqueteWords');
const enqueteStatus = document.getElementById('enqueteStatus');
const enqueteResults = document.getElementById('enqueteResults');
const enqueteTotal = document.getElementById('enqueteTotal');
const enqueteCopyBtn = document.getElementById('enqueteCopyBtn');
const enqueteLiveLabel = document.getElementById('enqueteLiveLabel');

const ENQUETE_MIN_WORDS = 2;
const ENQUETE_MAX_WORDS = 10;

let enqueteState = { active: false, question: '', live: '', options: [], total: 0, winner: '', tied: false, startedAt: 0, endedAt: 0, durationSec: 0, endsAt: 0 };
// Palavras em edição (antes de iniciar); espelham as opções quando ativas.
let enqueteDraftWords = [];
// Índices com a lista de votantes aberta.
const enqueteExpanded = new Set();
let enqueteStatusTimer = null;
let enqueteCountdownTimer = null;

function formatEnqueteCountdown(endsAt, nowMs) {
    const remainingSec = Math.max(0, Math.ceil((Number(endsAt) - Number(nowMs)) / 1000));
    const min = Math.floor(remainingSec / 60);
    const sec = remainingSec % 60;
    return `${String(min).padStart(2, '0')}:${String(sec).padStart(2, '0')}`;
}

function stopEnqueteCountdown() {
    if (enqueteCountdownTimer) {
        clearTimeout(enqueteCountdownTimer);
        enqueteCountdownTimer = null;
    }
}

function updateEnqueteCountdownBadge() {
    if (!enqueteTimerBadge) return;
    if (!enqueteState.active || !enqueteState.endsAt) {
        enqueteTimerBadge.hidden = true;
        enqueteTimerBadge.textContent = '';
        stopEnqueteCountdown();
        return;
    }
    const now = Date.now();
    enqueteTimerBadge.hidden = false;
    enqueteTimerBadge.textContent = `⏱ ${formatEnqueteCountdown(enqueteState.endsAt, now)}`;
    stopEnqueteCountdown();
    if (enqueteState.endsAt > now) {
        enqueteCountdownTimer = setTimeout(updateEnqueteCountdownBadge, 250);
    }
}

// ?live= da live fixada (mesma pinagem usada pelo Sorteio).
function enqueteQuery() {
    return sorteioLivePin ? '?live=' + encodeURIComponent(sorteioLivePin) : '';
}

// Fold local só para deduplicar a prévia (o backend valida de verdade).
function foldEnqueteWord(word) {
    return String(word || '')
        .normalize('NFD')
        .replace(/[\u0300-\u036f]/g, '')
        .toLowerCase()
        .replace(/[^\p{L}\p{N}\s]/gu, '')
        .replace(/\s+/g, ' ')
        .trim();
}

function showEnqueteStatus(message, isError) {
    if (!enqueteStatus) return;
    enqueteStatus.textContent = message;
    enqueteStatus.classList.toggle('error', Boolean(isError));
    enqueteStatus.hidden = !message;
    if (enqueteStatusTimer) clearTimeout(enqueteStatusTimer);
    if (message && !isError) {
        enqueteStatusTimer = setTimeout(() => { enqueteStatus.hidden = true; }, 4000);
    }
}

// Opções em exibição: as do servidor quando a enquete existe, senão as do rascunho.
function enqueteDisplayOptions() {
    if (enqueteState.options.length) {
        return enqueteState.options.map(option => ({
            word: option.word,
            votes: option.votes || 0,
            voters: option.voters || []
        }));
    }
    return enqueteDraftWords.map(word => ({ word, votes: 0, voters: [] }));
}

function renderEnqueteWords() {
    if (!enqueteWords) return;
    enqueteWords.innerHTML = '';
    const options = enqueteDisplayOptions();
    if (!options.length) {
        const empty = document.createElement('div');
        empty.className = 'enquete-words-empty';
        empty.textContent = 'Adicione pelo menos 2 palavras-alvo (ex.: sim e não).';
        enqueteWords.appendChild(empty);
        return;
    }
    for (const option of options) {
        const chip = document.createElement('span');
        chip.className = 'enquete-word-chip' + (enqueteState.active ? ' locked' : '');
        const label = document.createElement('span');
        label.textContent = option.word;
        chip.appendChild(label);
        // O "×" só edita o rascunho: com enquete iniciada ou resultado na tela as
        // palavras vêm do servidor e só mudam via "Limpar".
        if (!enqueteState.active && !enqueteState.options.length) {
            const remove = document.createElement('button');
            remove.type = 'button';
            remove.className = 'sorteio-remove-btn';
            remove.textContent = '×';
            remove.title = `Remover "${option.word}"`;
            remove.addEventListener('click', () => {
                enqueteDraftWords = enqueteDraftWords.filter(word => word !== option.word);
                renderEnquete();
            });
            chip.appendChild(remove);
        }
        enqueteWords.appendChild(chip);
    }
}

function enqueteWinnerLabel() {
    if (!enqueteState.winner) return '';
    if (enqueteState.tied) return 'Empate';
    return 'Vencedora';
}

// Banner do resultado final, exibido no topo das barras após encerrar a
// enquete: pergunta (se houver), vencedora/empate, total de votos e hora.
function buildEnqueteFinalBanner(total) {
    const banner = document.createElement('div');
    banner.className = 'enquete-final-banner';

    const title = document.createElement('div');
    title.className = 'enquete-final-title';
    let titleText = `Resultado final · ${total} voto(s)`;
    if (enqueteState.endedAt) {
        const ended = new Date(enqueteState.endedAt).toLocaleTimeString('pt-BR', { hour: '2-digit', minute: '2-digit' });
        titleText += ` · encerrada às ${ended}`;
    }
    title.textContent = titleText;
    banner.appendChild(title);

    if (enqueteState.question) {
        const question = document.createElement('div');
        question.className = 'enquete-final-question';
        question.textContent = enqueteState.question;
        banner.appendChild(question);
    }

    const verdict = document.createElement('div');
    verdict.className = 'enquete-final-winner';
    if (!enqueteState.winner) {
        verdict.textContent = 'Enquete encerrada sem votos válidos.';
    } else if (enqueteState.tied) {
        verdict.textContent = `🤝 Empate — vence por ordem de cadastro: "${enqueteState.winner}"`;
    } else {
        verdict.textContent = `🏆 Vencedora: "${enqueteState.winner}"`;
    }
    banner.appendChild(verdict);
    return banner;
}

function renderEnqueteResults() {
    if (!enqueteResults) return;
    enqueteResults.innerHTML = '';
    const options = enqueteDisplayOptions();
    const total = options.reduce((sum, option) => sum + option.votes, 0);
    if (enqueteTotal) enqueteTotal.textContent = String(total);
    if (enqueteCopyBtn) enqueteCopyBtn.hidden = total === 0;

    if (!options.length) {
        const empty = document.createElement('div');
        empty.className = 'sorteio-empty';
        empty.textContent = 'Sem enquete. Defina as palavras e clique em "Iniciar enquete".';
        enqueteResults.appendChild(empty);
        return;
    }

    // Resultado final (enquete encerrada com votos): banner destacado no topo.
    const finalResult = !enqueteState.active && enqueteState.options.length > 0 && total > 0;
    if (finalResult) {
        enqueteResults.appendChild(buildEnqueteFinalBanner(total));
    }

    const maxVotes = Math.max(...options.map(option => option.votes));
    for (const [index, option] of options.entries()) {
        const row = document.createElement('div');
        row.className = 'enquete-result-row';
        // Aberta: as à frente ficam destacadas; encerrada: só a vencedora, e
        // as opções empatadas ganham marcação sutil.
        let leading = option.votes > 0 && option.votes === maxVotes;
        if (finalResult) {
            leading = enqueteState.winner !== '' && option.word === enqueteState.winner;
            if (!leading && option.votes === maxVotes) row.classList.add('tied');
        }
        if (leading) row.classList.add('leading');

        const head = document.createElement('div');
        head.className = 'enquete-result-head';
        const word = document.createElement('span');
        word.className = 'enquete-result-word';
        word.textContent = option.word;
        head.appendChild(word);
        if (leading && !enqueteState.active && enqueteState.winner) {
            const badge = document.createElement('span');
            badge.className = 'enquete-winner-badge';
            badge.textContent = enqueteWinnerLabel();
            head.appendChild(badge);
        }
        const count = document.createElement('span');
        count.className = 'enquete-result-count';
        const pct = total ? Math.round((option.votes / total) * 100) : 0;
        count.textContent = `${option.votes} voto(s) · ${pct}%`;
        head.appendChild(count);
        row.appendChild(head);

        const bar = document.createElement('div');
        bar.className = 'enquete-result-bar';
        const fill = document.createElement('div');
        fill.className = 'enquete-result-fill';
        fill.style.width = `${pct}%`;
        bar.appendChild(fill);
        row.appendChild(bar);

        if (option.voters.length) {
            const toggle = document.createElement('button');
            toggle.type = 'button';
            toggle.className = 'enquete-voters-toggle';
            const open = enqueteExpanded.has(index);
            toggle.textContent = open
                ? 'ocultar quem votou'
                : `ver quem votou (${option.voters.length})`;
            toggle.addEventListener('click', () => {
                if (enqueteExpanded.has(index)) enqueteExpanded.delete(index);
                else enqueteExpanded.add(index);
                renderEnqueteResults();
            });
            row.appendChild(toggle);
            if (open) {
                const list = document.createElement('ul');
                list.className = 'enquete-voters';
                for (const voter of option.voters) {
                    const item = document.createElement('li');
                    item.textContent = voter.nickname || voter.uniqueId || '—';
                    list.appendChild(item);
                }
                row.appendChild(list);
            }
        }
        enqueteResults.appendChild(row);
    }
}

// Pinta o painel com o estado atual (REST ou eventos SSE).
function renderEnquete() {
    if (!enqueteResults) return;
    if (enqueteToggleBtn) {
        enqueteToggleBtn.textContent = enqueteState.active ? 'Encerrar enquete' : 'Iniciar enquete';
        enqueteToggleBtn.classList.toggle('active', enqueteState.active);
        enqueteToggleBtn.disabled = !enqueteState.active && enqueteDraftWords.length < ENQUETE_MIN_WORDS;
        enqueteToggleBtn.title = enqueteState.active
            ? 'Encerra a votação e mantém o resultado'
            : 'Abre a votação nos comentários do chat (mínimo de 2 palavras)';
    }
    if (enqueteQuestionInput && document.activeElement !== enqueteQuestionInput) {
        enqueteQuestionInput.value = enqueteState.question || '';
    }
    if (enqueteLiveLabel) {
        enqueteLiveLabel.textContent = enqueteState.live ? `· @${enqueteState.live}` : '';
    }
    // Com enquete aberta ou resultado na tela as palavras vêm do servidor:
    // editar só depois de "Limpar" (evita rascunho invisível).
    const wordsLocked = enqueteState.active || enqueteState.options.length > 0;
    if (enqueteWordInput) {
        enqueteWordInput.disabled = wordsLocked;
        enqueteWordInput.placeholder = wordsLocked
            ? 'Clique em "Limpar" para trocar as palavras'
            : 'Palavra-alvo (ex.: sim)';
    }
    if (enqueteAddWordBtn) enqueteAddWordBtn.disabled = wordsLocked;
    if (enqueteDurationSelect) {
        enqueteDurationSelect.disabled = enqueteState.active;
        if (enqueteState.durationSec && enqueteState.active) {
            enqueteDurationSelect.value = String(enqueteState.durationSec);
        }
    }
    updateEnqueteCountdownBadge();
    renderEnqueteWords();
    renderEnqueteResults();
}

// GET /api/enquete: estado completo (opções, votos, votantes, vencedora).
async function loadEnquete() {
    if (!enqueteResults) return;
    try {
        const response = await fetch('/api/enquete' + enqueteQuery());
        if (response.status === 409) {
            enqueteState = { active: false, question: '', live: '', options: [], total: 0, winner: '', tied: false, startedAt: 0, endedAt: 0, durationSec: 0, endsAt: 0 };
            renderEnquete();
            showEnqueteStatus('Conecte-se a uma live para usar a enquete.');
            return;
        }
        if (!response.ok) throw new Error('HTTP ' + response.status);
        const payload = await response.json();
        applyEnqueteStateView(payload);
        if (!payload.active && !enqueteDraftWords.length) {
            enqueteDraftWords = enqueteState.options.map(option => option.word);
            renderEnquete();
        }
    } catch (error) {
        console.error('[Frontend] Falha ao carregar enquete:', error);
    }
}

function applyEnqueteStateView(payload) {
    if (!payload) return;
    enqueteState = {
        active: Boolean(payload.active),
        question: payload.question || '',
        live: payload.live || '',
        options: payload.options || [],
        total: payload.total || 0,
        winner: payload.winner || '',
        tied: Boolean(payload.tied),
        startedAt: Number(payload.startedAt) || 0,
        endedAt: Number(payload.endedAt) || 0,
        durationSec: Number(payload.durationSec) || 0,
        endsAt: Number(payload.endsAt) || 0
    };
    if (!enqueteState.active && !enqueteDraftWords.length) {
        enqueteDraftWords = enqueteState.options.map(option => option.word);
    }
    renderEnquete();
}

// Adiciona uma palavra ao rascunho (o backend valida de novo ao iniciar).
function addEnqueteWord() {
    if (!enqueteWordInput || enqueteState.active || enqueteState.options.length) return;
    const word = enqueteWordInput.value.trim();
    if (!word) return;
    if (word.split(/\s+/).length > 1) {
        showEnqueteStatus('Cada opção deve ser uma única palavra.', true);
        return;
    }
    if (word.length > 40) {
        showEnqueteStatus('A palavra deve ter no máximo 40 caracteres.', true);
        return;
    }
    if (enqueteDraftWords.length >= ENQUETE_MAX_WORDS) {
        showEnqueteStatus(`A enquete aceita no máximo ${ENQUETE_MAX_WORDS} palavras.`, true);
        return;
    }
    const folded = foldEnqueteWord(word);
    if (enqueteDraftWords.some(existing => foldEnqueteWord(existing) === folded)) {
        showEnqueteStatus(`"${word}" já está na enquete.`, true);
        return;
    }
    enqueteDraftWords.push(word);
    enqueteWordInput.value = '';
    enqueteWordInput.focus();
    showEnqueteStatus('');
    renderEnquete();
}

async function startEnquete() {
    if (enqueteState.active) return;
    if (enqueteDraftWords.length < ENQUETE_MIN_WORDS) {
        showEnqueteStatus('A enquete precisa de no mínimo 2 palavras.', true);
        return;
    }
    // Reabrir com o resultado de uma enquete encerrada apaga a apuração: avisa.
    if (enqueteState.options.length && enqueteState.total > 0
        && !window.confirm('Iniciar uma nova enquete zera o resultado atual. Continuar?')) {
        return;
    }
    try {
        const durationSec = enqueteDurationSelect ? (parseInt(enqueteDurationSelect.value, 10) || 0) : 0;
        const response = await fetch('/api/enquete/start' + enqueteQuery(), {
            method: 'POST',
            headers: { 'Content-Type': 'application/json' },
            body: JSON.stringify({
                question: enqueteQuestionInput ? enqueteQuestionInput.value.trim() : '',
                words: enqueteDraftWords,
                durationSec
            })
        });
        const payload = await response.json().catch(() => ({}));
        if (!response.ok) {
            showEnqueteStatus(payload.error || 'Não foi possível iniciar a enquete.', true);
            return;
        }
        enqueteExpanded.clear();
        applyEnqueteStateView(payload);
        showEnqueteStatus('Enquete aberta! Os comentários com as palavras já valem voto.');
    } catch (error) {
        console.error('[Frontend] Erro ao iniciar enquete:', error);
        showEnqueteStatus('Erro ao iniciar a enquete.', true);
    }
}

async function stopEnquete() {
    try {
        const response = await fetch('/api/enquete/stop' + enqueteQuery(), {
            method: 'POST',
            headers: { 'Content-Type': 'application/json' }
        });
        const payload = await response.json().catch(() => ({}));
        if (!response.ok) {
            showEnqueteStatus(payload.error || 'Não foi possível encerrar a enquete.', true);
            return;
        }
        applyEnqueteStateView(payload);
        showEnqueteStatus(payload.winner
            ? `Enquete encerrada. Vencedora: "${payload.winner}".`
            : 'Enquete encerrada sem votos.');
    } catch (error) {
        console.error('[Frontend] Erro ao encerrar enquete:', error);
        showEnqueteStatus('Erro ao encerrar a enquete.', true);
    }
}

async function resetEnquete() {
    try {
        const response = await fetch('/api/enquete/reset' + enqueteQuery(), {
            method: 'POST',
            headers: { 'Content-Type': 'application/json' }
        });
        const payload = await response.json().catch(() => ({}));
        if (!response.ok) {
            showEnqueteStatus(payload.error || 'Não foi possível limpar a enquete.', true);
            return;
        }
        enqueteDraftWords = [];
        enqueteExpanded.clear();
        if (enqueteQuestionInput) enqueteQuestionInput.value = '';
        applyEnqueteStateView(payload);
        showEnqueteStatus('Enquete limpa.');
    } catch (error) {
        console.error('[Frontend] Erro ao limpar enquete:', error);
        showEnqueteStatus('Erro ao limpar a enquete.', true);
    }
}

async function copyEnqueteResult() {
    const options = enqueteDisplayOptions();
    const total = options.reduce((sum, option) => sum + option.votes, 0);
    if (!total) return;
    const lines = options
        .slice()
        .sort((a, b) => b.votes - a.votes)
        .map(option => `${option.word}: ${option.votes} voto(s) (${Math.round((option.votes / total) * 100)}%)`);
    if (enqueteState.question) lines.unshift(enqueteState.question);
    const text = lines.join('\n');
    try {
        if (navigator.clipboard && window.isSecureContext) {
            await navigator.clipboard.writeText(text);
        } else {
            const area = document.createElement('textarea');
            area.value = text;
            area.style.position = 'fixed';
            area.style.opacity = '0';
            document.body.appendChild(area);
            area.select();
            document.execCommand('copy');
            area.remove();
        }
        showEnqueteStatus('Resultado copiado.');
    } catch (error) {
        console.error('[Frontend] Erro ao copiar resultado:', error);
        showEnqueteStatus('Erro ao copiar.', true);
    }
}

// --- Eventos SSE da enquete ---

function handleEnqueteStateEvent(data) {
    // start/stop/reset: snapshot completo (opções, votos e votantes).
    enqueteState = {
        active: Boolean(data.active),
        question: data.question || '',
        live: enqueteState.live,
        options: data.options || [],
        total: data.total || 0,
        winner: data.winner || '',
        tied: Boolean(data.tied),
        startedAt: Number(data.startedAt) || 0,
        endedAt: Number(data.endedAt) || 0,
        durationSec: Number(data.durationSec) || 0,
        endsAt: Number(data.endsAt) || 0
    };
    if (enqueteState.options.length) {
        enqueteDraftWords = enqueteState.options.map(option => option.word);
    }
    // Snapshot remoto pode trocar as opções: índices abertos deixam de valer.
    enqueteExpanded.clear();
    renderEnquete();
}

function handleEnqueteVoteEvent(data) {
    if (!data || !data.uniqueId) return;
    // O payload traz as contagens autoritativas; a lista de votantes é
    // completada pelo evento (o backend já travou o voto no primeiro comentário).
    const counts = Array.isArray(data.counts) ? data.counts : [];
    enqueteState.options = enqueteState.options.map((option, index) => {
        const votes = counts[index] !== undefined ? counts[index] : option.votes;
        const voters = option.voters || [];
        const alreadyListed = voters.some(voter => (voter.uniqueId || '').toLowerCase() === String(data.uniqueId).toLowerCase());
        const nextVoters = (data.index === index && !alreadyListed)
            ? voters.concat([{ uniqueId: data.uniqueId, nickname: data.nickname || data.uniqueId }])
            : voters;
        return { ...option, votes, voters: nextVoters };
    });
    enqueteState.total = typeof data.total === 'number' ? data.total : enqueteState.total + 1;
    renderEnqueteResults();
}

function handleEnqueteResultEvent(data) {
    if (!data) return;
    enqueteState.active = Boolean(data.active);
    enqueteState.winner = data.winner || '';
    enqueteState.tied = Boolean(data.tied);
    if (Array.isArray(data.options)) enqueteState.options = data.options;
    enqueteState.startedAt = Number(data.startedAt) || enqueteState.startedAt;
    enqueteState.endedAt = Number(data.endedAt) || enqueteState.endedAt;
    renderEnquete();
    if (enqueteState.winner) {
        showEnqueteStatus(`Enquete encerrada. Vencedora: "${enqueteState.winner}".`);
    }
}

if (enqueteAddWordBtn) enqueteAddWordBtn.addEventListener('click', addEnqueteWord);
if (enqueteWordInput) enqueteWordInput.addEventListener('keydown', event => {
    if (event.key === 'Enter') {
        event.preventDefault();
        addEnqueteWord();
    }
});
if (enqueteToggleBtn) enqueteToggleBtn.addEventListener('click', () => {
    if (enqueteState.active) stopEnquete();
    else startEnquete();
});
if (enqueteResetBtn) enqueteResetBtn.addEventListener('click', resetEnquete);
if (enqueteCopyBtn) enqueteCopyBtn.addEventListener('click', copyEnqueteResult);

renderEnquete();
