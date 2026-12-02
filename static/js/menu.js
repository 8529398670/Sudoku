// The Play screen's toolbar (in the navbar) and the game's dialogs: the ⋯ menu (a Bootstrap
// dropdown), New Game, Help, Settings, the solved summary, and
// confirmations (Dom.confirm). Dialogs are Bootstrap modals, which bring
// focus trapping and Esc-to-close.
const Menu = {
  newGameRequired: false,

  init() {
    Dom.all( "#more-menu [data-action]" ).forEach( function ( item ) {
      item.addEventListener( "click" , function () { Play.action( item.getAttribute( "data-action" ) ); } );
    } );

    Dom.all( ".difficulty-button" ).forEach( function ( button ) {
      button.addEventListener( "click" , function () { Menu.openNewGame( false ); } );
    } );
    Dom.get( "help-button" ).addEventListener( "click" , function () { Menu.open( "help-dialog" ); } );
    Dom.get( "settings-button" ).addEventListener( "click" , function () { Menu.open( "settings-dialog" ); } );
    Dom.get( "print-button" ).addEventListener( "click" , function () { Play.print(); } );

    this.buildNewGame();
    Dom.get( "new-game-dialog" ).addEventListener( "hide.bs.modal" , function ( event ) {
      // With no puzzle behind it there is nothing to go back to.
      if ( Menu.newGameRequired ) event.preventDefault();
    } );

    Dom.get( "solved-new-game" ).addEventListener( "click" , function () {
      Menu.close( "solved-dialog" );
      Menu.openNewGame( false );
    } );
    Dom.get( "solved-stats" ).addEventListener( "click" , function () { Menu.close( "solved-dialog" ); } );
  },

  modal( id ) {
    const element = Dom.get( id );
    return element ? bootstrap.Modal.getOrCreateInstance( element ) : null;
  },

  open( id ) {
    const modal = this.modal( id );
    if ( modal ) modal.show();
  },

  close( id ) {
    const modal = this.modal( id );
    if ( modal ) modal.hide();
  },

  // Whether any of the game's dialogs (or the app's) is on screen: the
  // keyboard leaves the board alone then.
  anyOpen() {
    return document.querySelector( ".modal.show" ) !== null;
  },

  // The required New Game dialog has no way out but picking a game, so its
  // backdrop and Esc do nothing then.
  setRequired( required ) {
    this.newGameRequired = required;
    const element = Dom.get( "new-game-dialog" );
    const modal = bootstrap.Modal.getInstance( element );
    if ( modal ) modal.dispose();
    bootstrap.Modal.getOrCreateInstance( element , { backdrop: required ? "static" : true , keyboard: !required } );
  },

  buildNewGame() {
    [ "daily" , "random" ].forEach( function ( kind ) {
      const holder = Dom.get( kind + "-options" );
      Engine.DIFFICULTIES.forEach( function ( difficulty ) {
        holder.appendChild( Dom.el( "div" , { class: "col" , children: [ Dom.el( "button" , {
          class: "btn btn-outline-secondary w-100 d-flex flex-column align-items-center difficulty-option",
          attrs: { type: "button" , "data-kind": kind , "data-difficulty": difficulty },
          children: [
            Dom.el( "span" , { class: "fw-semibold option-name" , text: I18n.get( "game.difficulty_" + difficulty ) } ),
            Dom.el( "span" , { class: "small option-badge" } ),
          ],
          on: { click: function () {
            Menu.newGameRequired = false;
            Menu.close( "new-game-dialog" );
            Play.startGame( kind , difficulty );
          } },
        } ) ] } ) );
      } );
    } );
  },

  // Today's dailies show whether they are solved or under way, from saved
  // games and from results (a solved daily may have been pruned from games).
  openNewGame( required ) {
    this.setRequired( required );
    Dom.show( Dom.get( "new-game-close" ) , !required );
    const today = Generator.today();
    Dom.all( "#daily-options .difficulty-option" ).forEach( function ( button ) {
      const id = Generator.dailyId( today , button.getAttribute( "data-difficulty" ) );
      const saved = SyncStore.game( id );
      const solved = SyncStore.results.some( function ( result ) { return result.game_id === id && result.outcome === "solved"; } );
      let badge = "";
      let state = "";
      if ( solved || ( saved && saved.status === "solved" ) ) {
        badge = I18n.get( "new_game.badge_solved" );
        state = "solved";
      } else if ( saved && saved.status === "revealed" ) {
        badge = I18n.get( "new_game.badge_revealed" );
        state = "revealed";
      } else if ( saved ) {
        badge = I18n.get( "new_game.badge_in_progress" );
        state = "playing";
      }
      Dom.text( button.querySelector( ".option-badge" ) , badge );
      button.setAttribute( "data-state" , state );
    } );
    Dom.text( Dom.get( "daily-date" ) , Generator.displayDate( today ) );
    this.open( "new-game-dialog" );
  },

  // The app's own confirm dialog, with this question and yes button.
  async confirm( messageKey , yesKey ) {
    const ok = Dom.get( "confirm-ok" );
    const usual = ok.textContent;
    Dom.text( ok , I18n.get( yesKey ) );
    try {
      return await Dom.confirm( I18n.get( messageKey ) );
    } finally {
      Dom.text( ok , usual );
    }
  },

  // hints: false when this player has no hints, so the summary leaves the
  // count out rather than show a feature they never had.
  showSolved( game , hints ) {
    Dom.text( Dom.get( "solved-summary" ) , I18n.format( "solved.summary" , {
      difficulty: I18n.get( "game.difficulty_" + game.meta.difficulty ),
      // The same rounding as the recorded result, so this matches the stats.
      time: game.formatDuration( Math.round( game.elapsedMs() / 1000 ) ),
    } ) );
    Dom.text( Dom.get( "solved-details" ) , I18n.format( hints === false ? "solved.details_no_hints" : "solved.details" , {
      errors: game.errors,
      hints: game.hints,
    } ) );
    this.open( "solved-dialog" );
  },
};
