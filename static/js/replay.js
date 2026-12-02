// The admin's Replay screen: one recorded game, at /admin/replay/<user id>/<game id>.
//
// A journal is keyframes (the whole game, sent when it was opened or reset)
// and, for every event, the cells it changed. Step n is the board after
// event n. Rebuilding it means starting from the nearest checkpoint -- a
// copy of the board kept every CHECKPOINT events -- and applying the changes
// after it, so jumping anywhere in a long game stays instant.
//
// The board is its own (Board.create on #replay-board), drawn from a private
// copy of Game (this.game), loaded with the first keyframe and then
// overwritten with each step's arrays. The game's own Game and Board are never
// touched, and nothing here changes anything stored.
//
// The screen is opened by the "nav" event (nav.js), which fires on every change
// of address.
const Replay = {
  userId: null,
  game: null,        // a Game of its own, never the one being played
  board: null,       // a Board of its own, on #replay-board
  turn: 0,           // each load's number, so an older answer arriving late is dropped
  journal: null,
  events: [],
  devices: {},
  sessionNumbers: {},
  checkpoints: [],
  index: 0,          // 0-based event index on screen
  timer: null,
  items: [],         // the event list's <li> per event

  CHECKPOINT: 200,
  FIELDS: [ "values" , "notes" , "struck" , "wrong" , "revealed" ],
  ZONE: "America/New_York",
  PATH: /^\/admin\/replay\/([0-9]{1,20})\/([^/]+)$/,
  SETTINGS: { highlight_conflicts: true , highlight_identical: true , highlight_row_col: false , highlight_box: false },

  init( me ) {
    this.game = Object.create( Game );
    this.board = Board.create( Dom.get( "replay-board" ) , function () {} );
    this.wire();
    window.addEventListener( "nav" , ( event ) => {
      if ( event.detail.screen === "replay" ) this.open();
      else this.stop();
    } );
  },

  // The player and game the address names, or null when it names none.
  idsFromPath() {
    const match = this.PATH.exec( Nav.clean( window.location.pathname ) );
    if ( !match ) return null;
    try {
      return { userId: match[ 1 ] , gameId: decodeURIComponent( match[ 2 ] ) };
    } catch ( error ) {
      return null;
    }
  },

  async open() {
    this.stop();
    this.turn += 1;
    const turn = this.turn;
    const ids = this.idsFromPath();
    Dom.show( Dom.get( "replay-none" ) , ids === null );
    Dom.show( Dom.get( "replay-content" ) , false );
    this.journal = null;
    if ( ids === null ) return;
    this.userId = ids.userId;
    let reply = null;
    try {
      reply = await Api.userJournal( ids.userId , ids.gameId );
    } catch ( error ) {
      if ( turn === this.turn ) this.fail( error.status === 401 || error.status === 403 ? "history.not_admin" : "replay.load_failed" );
      return;
    }
    if ( turn !== this.turn ) return;
    this.journal = reply.journal;
    this.devices = reply.devices || {};
    this.events = this.journal.events || [];
    // Normally the first event is the game as it was opened. If that post
    // was lost, the first keyframe comes later (or never), and the puzzle
    // comes from the player's saved copy of the game instead; either way
    // the board before the first keyframe is built up from the givens.
    if ( this.events.length === 0 ) return this.fail( "replay.load_failed" );
    const first = this.events.find( function ( event ) { return event.state && Game.isValidState( event.state ); } );
    const start = first ? first.state : reply.fallback_state;
    if ( !start || Game.isValidState( start ) === false ) return this.fail( "replay.load_failed" );

    this.game.load( start );
    Dom.show( Dom.get( "replay-partial" ) , !this.events[ 0 ].state );
    this.sessionNumbers = {};
    this.checkpoints = [];
    this.numberSessions();
    this.buildCheckpoints();

    Dom.show( Dom.get( "replay-content" ) , true );
    this.renderHeader( reply.user );
    this.renderList();
    this.show( this.events.length - 1 );
  },

  fail( key ) {
    this.journal = null;
    App.showError( I18n.get( key ) );
  },

  // --- rebuilding the board ------------------------------------------------------

  blank() {
    return {
      values: new Array( 81 ).fill( 0 ),
      notes: new Array( 81 ).fill( 0 ),
      struck: new Array( 81 ).fill( 0 ),
      wrong: new Array( 81 ).fill( 0 ),
      revealed: new Array( 81 ).fill( 0 ),
      auto: false,
    };
  },

  copy( board ) {
    return {
      values: board.values.slice(),
      notes: board.notes.slice(),
      struck: board.struck.slice(),
      wrong: board.wrong.slice(),
      revealed: board.revealed.slice(),
      auto: board.auto,
    };
  },

  apply( board , event ) {
    if ( event.state && Game.isValidState( event.state ) ) {
      board.values = Engine.decode( event.state.values );
      board.notes = Game.unpackMasks( event.state.notes );
      board.struck = Game.unpackMasks( event.state.struck );
      board.wrong = Game.unpackFlags( event.state.wrong );
      board.revealed = Game.unpackFlags( event.state.revealed );
      board.auto = event.state.auto === true;
    }
    const fields = this.FIELDS;
    ( event.ch || [] ).forEach( function ( change ) {
      board[ fields[ change[ 0 ] ] ][ change[ 1 ] ] = change[ 2 ];
    } );
    if ( typeof event.a === "boolean" ) board.auto = event.a;
  },

  // checkpoints[ k ] is the board after event k * CHECKPOINT. Before any
  // keyframe, the board starts as the puzzle's givens.
  buildCheckpoints() {
    const board = this.blank();
    board.values = this.game.puzzle.slice();
    for ( let i = 0; i < this.events.length; i += 1 ) {
      this.apply( board , this.events[ i ] );
      if ( i % this.CHECKPOINT === 0 ) this.checkpoints.push( this.copy( board ) );
    }
  },

  boardAt( index ) {
    const k = Math.floor( index / this.CHECKPOINT );
    const board = this.copy( this.checkpoints[ k ] );
    for ( let i = k * this.CHECKPOINT + 1; i <= index; i += 1 ) this.apply( board , this.events[ i ] );
    return board;
  },

  // --- text --------------------------------------------------------------------

  numberSessions() {
    const numbers = this.sessionNumbers;
    let next = 1;
    this.events.forEach( function ( event ) {
      if ( numbers[ event.sid ] === undefined ) numbers[ event.sid ] = next++;
    } );
  },

  when( unixMs , timeOnly ) {
    const parts = {};
    new Intl.DateTimeFormat( "en-US" , {
      timeZone: this.ZONE , year: "numeric" , month: "2-digit" , day: "2-digit",
      hour: "2-digit" , minute: "2-digit" , second: "2-digit" , hourCycle: "h23",
    } ).formatToParts( new Date( unixMs ) ).forEach( function ( part ) { parts[ part.type ] = part.value; } );
    const time = parts.hour + ":" + parts.minute + ":" + parts.second;
    return timeOnly ? time : parts.year + "-" + parts.month + "-" + parts.day + " " + time + " ET";
  },

  cellName( cell ) {
    return "r" + ( Math.floor( cell / 9 ) + 1 ) + "c" + ( cell % 9 + 1 );
  },

  technique( name ) {
    return I18n.get( "hints.name." + name ) || name || "";
  },

  // The same wording as the download's moves files (sudoku_export.go).
  detail( event ) {
    const level = event.lv ? I18n.get( "hints.level_" + event.lv ) : "";
    let text = "";
    if ( event.k === "open" ) text = I18n.get( "history.open." + event.ac );
    if ( event.k === "hint" ) {
      text = !event.hk || event.hk === "technique" ? this.technique( event.tech ) : I18n.get( "history.hint_kind." + event.hk );
      if ( level ) text += " · " + level;
    }
    if ( event.k === "hint_level" ) text = level;
    if ( event.k === "hint_apply" ) {
      text = I18n.get( "history.apply." + event.ac );
      if ( event.tech ) text = this.technique( event.tech ) + " · " + text;
    }
    if ( event.k === "check_cell" ) text = I18n.get( "history.verdict." + event.v );
    if ( event.k === "check_puzzle" ) text = I18n.format( "history.check_found" , { count: event.n || 0 } );
    if ( event.k === "auto" ) text = I18n.get( event.a ? "history.auto_on" : "history.auto_off" );
    if ( event.k === "finish" ) text = I18n.get( "history.status." + event.st );
    return text;
  },

  describe( event ) {
    let text = I18n.get( "history.action." + event.k ) || event.k;
    const where = [];
    if ( typeof event.c === "number" ) where.push( this.cellName( event.c ) );
    if ( event.d ) where.push( String( event.d ) );
    if ( where.length > 0 ) text += " " + where.join( " = " );
    const detail = this.detail( event );
    if ( detail ) text += " — " + detail;
    return text;
  },

  // --- drawing -----------------------------------------------------------------

  renderHeader( user ) {
    const meta = this.game.meta;
    const difficulty = I18n.get( "game.difficulty_" + meta.difficulty ) || meta.difficulty;
    const kind = meta.kind === "daily" ? I18n.format( "history.kind_daily" , { date: meta.date } ) : I18n.get( "history.kind_random" );
    Dom.text( Dom.get( "replay-heading" ) , user.display_name + " · " + difficulty + " · " + kind );
    Dom.text( Dom.get( "replay-sub" ) , this.journal.game_id );
    Dom.get( "replay-back" ).setAttribute( "href" , "/admin/history/" + encodeURIComponent( this.userId ) );
    Dom.show( Dom.get( "replay-truncated" ) , this.journal.truncated === true );
  },

  renderList() {
    const list = Dom.get( "replay-events" );
    Dom.clear( list );
    const self = this;
    let session = null;
    this.items = this.events.map( function ( event , index ) {
      if ( event.sid !== session ) {
        session = event.sid;
        list.appendChild( Dom.el( "li" , { class: "session-start" , text: I18n.format( "replay.session" , {
          n: self.sessionNumbers[ event.sid ] , device: self.devices[ event.sid ] || "",
        } ) + " · " + self.when( event.t ) } ) );
      }
      const item = Dom.el( "li" , {
        on: { click: function () { self.stop(); self.show( index ); } },
        children: [
          Dom.el( "span" , { class: "event-n" , text: String( index + 1 ) } ),
          Dom.el( "span" , { class: "event-time" , text: self.when( event.t , true ) } ),
          Dom.el( "span" , { text: self.describe( event ) } ),
        ],
      } );
      list.appendChild( item );
      return item;
    } );
    const scrubber = Dom.get( "replay-scrubber" );
    scrubber.max = String( this.events.length );
  },

  show( index ) {
    const target = Math.max( 0 , Math.min( this.events.length - 1 , index ) );
    if ( this.items[ this.index ] ) this.items[ this.index ].classList.remove( "is-current" );
    this.index = target;
    const event = this.events[ target ];
    const board = this.boardAt( target );

    const game = this.game;
    game.values = board.values;
    game.notes = board.notes;
    game.struck = board.struck;
    game.wrong = board.wrong;
    game.revealed = board.revealed;
    game.auto = board.auto;
    game.refreshAuto();
    game.selected = typeof event.c === "number" ? event.c : -1;
    const changed = [];
    ( event.ch || [] ).forEach( function ( change ) {
      if ( changed.indexOf( change[ 1 ] ) === -1 ) changed.push( change[ 1 ] );
    } );
    this.board.render( game , this.SETTINGS , { hintCells: changed } );

    const item = this.items[ target ];
    item.classList.add( "is-current" );
    this.reveal( item );
    Dom.get( "replay-scrubber" ).value = String( target + 1 );
    Dom.text( Dom.get( "replay-counter" ) , I18n.format( "replay.step" , { n: target + 1 , total: this.events.length } ) );
    Dom.text( Dom.get( "replay-action" ) , this.describe( event ) );
    Dom.text( Dom.get( "replay-when" ) , this.when( event.t ) + " · " + I18n.format( "replay.session" , {
      n: this.sessionNumbers[ event.sid ] , device: this.devices[ event.sid ] || "",
    } ) );
    Dom.text( Dom.get( "replay-stats" ) , [
      I18n.format( "replay.clock" , { time: game.formatDuration( ( event.el || 0 ) / 1000 ) } ),
      I18n.format( "replay.mistakes" , { count: event.er || 0 } ),
      I18n.format( "replay.hints" , { count: event.hn || 0 } ),
      I18n.get( "history.status." + event.st ),
    ].join( " · " ) );
    Dom.get( "replay-first" ).disabled = target === 0;
    Dom.get( "replay-prev" ).disabled = target === 0;
    Dom.get( "replay-next" ).disabled = target === this.events.length - 1;
    Dom.get( "replay-last" ).disabled = target === this.events.length - 1;
  },

  // Scrolls the event list, and only the list, to keep item in view.
  reveal( item ) {
    const list = Dom.get( "replay-events" );
    const top = item.getBoundingClientRect().top - list.getBoundingClientRect().top + list.scrollTop;
    if ( top < list.scrollTop ) list.scrollTop = top - item.offsetHeight;
    else if ( top + item.offsetHeight > list.scrollTop + list.clientHeight ) list.scrollTop = top + item.offsetHeight - list.clientHeight;
  },

  // --- controls ----------------------------------------------------------------

  wire() {
    const self = this;
    Dom.get( "replay-first" ).addEventListener( "click" , function () { self.stop(); self.show( 0 ); } );
    Dom.get( "replay-prev" ).addEventListener( "click" , function () { self.stop(); self.show( self.index - 1 ); } );
    Dom.get( "replay-next" ).addEventListener( "click" , function () { self.stop(); self.show( self.index + 1 ); } );
    Dom.get( "replay-last" ).addEventListener( "click" , function () { self.stop(); self.show( self.events.length - 1 ); } );
    Dom.get( "replay-play" ).addEventListener( "click" , function () { self.togglePlay(); } );
    Dom.get( "replay-speed" ).addEventListener( "change" , function () { if ( self.timer ) self.play(); } );
    Dom.get( "replay-scrubber" ).addEventListener( "input" , function ( event ) {
      self.stop();
      self.show( Number( event.target.value ) - 1 );
    } );
    Dom.get( "replay-continue" ).addEventListener( "click" , function () { self.continueHere(); } );
    document.addEventListener( "keydown" , function ( event ) {
      // Only while this screen is showing a game, and not when the key means
      // something else: typing in a field, a modifier, or a press on a button or link.
      if ( self.journal === null || !Dom.get( "replay-panel" ).classList.contains( "view-active" ) ) return;
      if ( event.altKey || event.ctrlKey || event.metaKey || document.querySelector( ".modal.show" ) ) return;
      if ( event.target.closest && event.target.closest( "input, select, textarea" ) ) return;
      if ( ( event.key === " " || event.key === "Enter" ) && event.target.closest && event.target.closest( "button, a" ) ) return;
      if ( event.key === "ArrowLeft" ) self.show( self.index - 1 );
      else if ( event.key === "ArrowRight" ) self.show( self.index + 1 );
      else if ( event.key === "Home" ) self.show( 0 );
      else if ( event.key === "End" ) self.show( self.events.length - 1 );
      else if ( event.key === " " ) self.togglePlay();
      else return;
      event.preventDefault();
    } );
  },

  togglePlay() {
    if ( this.timer ) this.stop();
    else this.play();
  },

  play() {
    window.clearInterval( this.timer );
    if ( this.index >= this.events.length - 1 ) this.show( 0 );
    const self = this;
    this.timer = window.setInterval( function () {
      if ( self.index >= self.events.length - 1 ) return self.stop();
      self.show( self.index + 1 );
    } , Number( Dom.get( "replay-speed" ).value ) );
    this.paintPlay( true );
  },

  paintPlay( playing ) {
    Dom.get( "replay-play-icon" ).className = playing ? "bi bi-pause-fill" : "bi bi-play-fill";
    Dom.text( Dom.get( "replay-play-label" ) , I18n.get( playing ? "replay.pause" : "replay.play" ) );
  },

  stop() {
    window.clearInterval( this.timer );
    this.timer = null;
    this.paintPlay( false );
  },

  // The board on screen as a brand-new game: the same givens, the player's
  // digits and pencil marks as they stood, and nothing else -- no clock,
  // mistakes, hints, or undo. It opens in a new tab as a temporary game
  // (see Play.openContinue), carried in the link.
  continueHere() {
    const board = this.boardAt( this.index );
    const now = Date.now();
    const meta = this.game.meta;
    const state = {
      v: this.game.STATE_VERSION,
      id: meta.id,
      kind: meta.kind,
      date: meta.date,
      difficulty: meta.difficulty,
      seed: meta.seed,
      puzzle: Engine.encode( this.game.puzzle ),
      solution: Engine.encode( this.game.solution ),
      values: Engine.encode( board.values ),
      notes: this.game.packMasks( board.notes ),
      struck: this.game.packMasks( board.struck ),
      wrong: [],
      revealed: [],
      auto: board.auto,
      errors: 0,
      hints: 0,
      status: "playing",
      elapsed: 0,
      started_at: now,
      updated_at: now,
      finished_at: 0,
    };
    window.open( Links.continuePath( state ) , "_blank" , "noopener" );
  },
};

