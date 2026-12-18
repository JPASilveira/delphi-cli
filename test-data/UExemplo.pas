unit UExemplo;

interface

uses
  Windows, Messages, SysUtils, Classes, Graphics, Controls, Forms, Dialogs,
  StdCtrls;

type
  TFExemplo = class(TForm)
    BtnConfirmar: TButton;
    LblStatus: TLabel;
    procedure BtnConfirmarClick(Sender: TObject);
  private
    procedure ProcessarOperacao;
  public
    function ValidarDescricao(const Texto: string): Boolean;
  end;

var
  FExemplo: TFExemplo;

implementation

{$R *.dfm}

{ TFExemplo }

procedure TFExemplo.ProcessarOperacao;
begin
  // Rotina de exemplo em Windows-1252 com acentos e cedilha
  LblStatus.Caption := 'Gerando Produção Automática...';
  try
    if not ValidarDescricao(LblStatus.Caption) then
    begin
      ShowMessage('Não foi possível confirmar a operação.');
      Exit;
    end;
    LblStatus.Caption := 'Produção Automática concluída com êxito!';
  except
    on E: Exception do
      ShowMessage('Erro na execução: ' + E.Message);
  end;
end;

function TFExemplo.ValidarDescricao(const Texto: string): Boolean;
begin
  Result := Trim(Texto) <> '';
end;

procedure TFExemplo.BtnConfirmarClick(Sender: TObject);
begin
  ProcessarOperacao;
end;

end.
