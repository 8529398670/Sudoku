// The game inside the app's shell. Play and Training are two screens with
// one board between them: #game-stage (the board, the number pad, the hint
// panel) is built once, and moves into whichever of #play-slot and
// #train-slot belongs to the screen being shown. Board, Controls, Keyboard,
// Hint and Layout are set up once here, and hand every tap and key to the
// screen holding the board -- its controller, Play or Trainer.
//
// A controller has:
//   stage()   what the shared pieces do for it: select, controls, hint,
//             layout (Layout.configure's options), keyHint and generating
//             (language.yaml keys for the text under the pad and on the
//             board while a puzzle is made)
//   shown()   it has the board now
//   hidden()  another screen took it
// and the methods Keyboard calls (input, erase, undo, toggleMode, action,
// move), which the keyboard proxy below forwards to it.
//
// The game is everyone's: App.init runs this before deciding between the
// signed-in and signed-out screens. Signed out, progress stays in this
// browser (sync.js).
const GameShell = {
  // The controller holding the board, or null when no game screen shows.
  active: null,
  handlers: null,
  screens: {},

  async init( me ) {
    await SyncStore.load( me );
    if ( me.viewing ) {
      // Opened through a view link: the player's stats can be read, but a
      // puzzle cannot be played, so Play and Training are not offered and the
      // board is never set up (the server refuses every write anyway).
      Stats.init();
      Nav.fallback = "stats";
      Dom.show( Dom.get( "play-view" ) , false );
      Dom.show( Dom.get( "train-view" ) , false );
      return;
    }
    let features = null;
    if ( me.authenticated ) {
      try {
        features = ( await Api.sudokuFeatures() ).features;
      } catch ( error ) { /* everything on, as for a signed-out player */ }
    }

    GameSettings.init( SyncStore.settings , function ( name ) {
      if ( GameShell.active === Play ) Play.onSettingChanged( name );
      else if ( GameShell.active ) {
        Layout.apply( GameSettings.values );
        GameShell.active.render();
      }
    } );
    Generator.init();
    Board.init( Dom.get( "board" ) , function ( cell ) { GameShell.call( "select" , cell ); } );
    Controls.init( {
      onDigit: function ( digit ) { GameShell.control( "onDigit" , digit ); },
      onErase: function () { GameShell.control( "onErase" ); },
      onUndo: function () { GameShell.control( "onUndo" ); },
      onMode: function ( mode ) { GameShell.control( "onMode" , mode ); },
      onAuto: function ( on ) { GameShell.control( "onAuto" , on ); },
    } );
    Keyboard.init( this.keyboardTarget() );
    Hint.init( {
      onChange: function () { GameShell.hint( "onChange" ); },
      onApply: function ( action ) { GameShell.hint( "onApply" , action ); },
      onLevel: function ( level ) { GameShell.hint( "onLevel" , level ); },
      onClose: function () { GameShell.hint( "onClose" ); },
    } );
    Layout.init();
    Stats.init();

    this.screens = {
      play: { controller: Play , slot: "play-slot" },
      train: { controller: Trainer , slot: "train-slot" },
    };
    // Nav says which screen is showing; the board follows it.
    window.addEventListener( "nav" , function ( event ) { GameShell.follow( event.detail.screen ); } );

    await Play.init( me , features );
    try {
      await Trainer.init( me );
    } catch ( error ) {
      // Training failing to start must not take Play down with it.
      Dom.show( Dom.get( "train-view" ) , false );
      throw error;
    }
  },

  follow( screen ) {
    // The Play controls in the navbar and sidebar show only on Play, and
    // Training's only on Training.
    document.documentElement.classList.toggle( "play-active" , screen === "play" );
    document.documentElement.classList.toggle( "train-active" , screen === "train" );
    const target = this.screens[ screen ];
    if ( target ) this.mount( target.controller , target.slot );
    else this.park();
  },

  mount( controller , slotId ) {
    if ( this.active === controller ) return;
    this.leave();
    const stage = Dom.get( "game-stage" );
    Dom.get( slotId ).appendChild( stage );
    this.active = controller;
    this.handlers = controller.stage();
    Hint.close();
    Layout.configure( GameSettings.values , this.handlers.layout );
    Dom.text( Dom.get( "key-hint" ) , I18n.get( this.handlers.keyHint ) );
    Dom.text( Dom.get( "generating-text" ) , I18n.get( this.handlers.generating ) );
    Dom.show( Dom.get( "drill-panel" ) , controller === Trainer );
    Dom.show( Dom.get( "review-bar" ) , false );
    Dom.show( Dom.get( "auto-candidate-row" ) , controller === Play && Play.features.auto_candidate );
    Dom.show( stage , true );
    controller.shown();
  },

  // No game screen is showing: the board waits, out of sight, for the next.
  park() {
    if ( this.active === null ) return;
    this.leave();
    Dom.show( Dom.get( "game-stage" ) , false );
  },

  leave() {
    const previous = this.active;
    this.active = null;
    this.handlers = null;
    if ( previous ) previous.hidden();
  },

  call( name , ...args ) {
    if ( this.handlers && this.handlers[ name ] ) return this.handlers[ name ]( ...args );
  },

  control( name , ...args ) {
    if ( this.handlers && this.handlers.controls[ name ] ) return this.handlers.controls[ name ]( ...args );
  },

  hint( name , ...args ) {
    if ( this.handlers && this.handlers.hint[ name ] ) return this.handlers.hint[ name ]( ...args );
  },

  // What Keyboard talks to: whichever controller holds the board. With none,
  // Keyboard.ours keeps the keys away from the board altogether.
  keyboardTarget() {
    return new Proxy( {} , {
      get( target , name ) {
        const controller = GameShell.active;
        if ( !controller || typeof controller[ name ] !== "function" ) return undefined;
        return controller[ name ].bind( controller );
      },
    } );
  },
};
