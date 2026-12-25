using System.Windows;
using System.Windows.Controls;
using System.Windows.Input;
using Microsoft.Win32;
using PaleticaStudio.Core;
using PaleticaStudio.Views;
namespace PaleticaStudio;

public partial class MainWindow
{
    bool ConfirmDiscard()
    {
        if(!dirty||source==null)return true;
        var answer=MessageBox.Show(this,"Сохранить изменения в проекте перед продолжением?","Несохранённый проект",MessageBoxButton.YesNoCancel,MessageBoxImage.Question);
        return answer==MessageBoxResult.No||(answer==MessageBoxResult.Yes&&SaveProject());
    }
    void SaveProject_Click(object sender,RoutedEventArgs e)=>SaveProject();
    bool SaveProject()
    {
        if(source==null||busy)return false;
        try
        {
            var options=ReadOptions();string path=projectPath;
            if(path.Length==0)
            {
                var dialog=new SaveFileDialog{Title="Сохранить редактируемый проект",Filter="Проект Paletica|*.paletica-project",FileName=options.Id+".paletica-project",DefaultExt=".paletica-project",AddExtension=true};
                if(dialog.ShowDialog(this)!=true)return false;path=dialog.FileName;
            }
            Storage.SaveProject(path,new(){SourceName=sourceName,ImagePng=sourcePng,Crop=CropCanvas.Crop,WorkCrop=workCrop,Options=options,ActiveOptions=activeOptions.Copy(),NeedsGenerate=needsGenerate,WorkSide=draft?.Side??0,Labels=draft?.Labels??[],Palette=draft?.Palette??[],Overrides=draft?.Overrides??[],ImportedRecipes=catalog.ProjectRecipes(draft?.Palette??[])});
            projectPath=path;dirty=false;Title="Paletica Studio — "+Path.GetFileName(path);StatusText.Text="Проект сохранён: "+path;return true;
        }
        catch(Exception ex){Error(ex);return false;}
    }
    async void OpenProject_Click(object sender,RoutedEventArgs e)
    {
        var dialog=new OpenFileDialog{Title="Открыть проект",Filter="Проект Paletica|*.paletica-project"};
        if(dialog.ShowDialog(this)==true&&ConfirmDiscard())await LoadProjectAsync(dialog.FileName);
    }
    public async Task LoadProjectAsync(string path)
    {
        await Operation(async token=>
        {
            var p=Storage.LoadProject(path);var nextSource=Imaging.Decode(p.ImagePng);Imaging.ValidateCrop(p.Crop,nextSource.PixelWidth,nextSource.PixelHeight);
            var nextCatalog=new RecipeCatalog();nextCatalog.Import(p.ImportedRecipes);
            if(p.Palette.Any(s=>!nextCatalog.Contains(s.Recipe)))throw new FormatException("В проекте есть рецепт без подтверждённого источника или проверенного расчёта.");
            var wc=p.WorkCrop??p.Crop;var active=p.ActiveOptions??p.Options;Draft? next=null;System.Windows.Media.Imaging.BitmapSource? image=null;
            if(p.WorkSide>0)
            {
                Imaging.ValidateCrop(wc,nextSource.PixelWidth,nextSource.PixelHeight);image=Imaging.Crop(nextSource,wc,p.WorkSide);
                if(image.PixelWidth!=p.WorkSide)throw new FormatException("Размер карты областей не совпадает с исходным кадром.");
                var pixels=Imaging.Pixels(image);
                next=await Task.Run(()=>
                {
                    var d=new Draft{Side=p.WorkSide,Labels=p.Labels,Palette=p.Palette,Overrides=p.Overrides,SourceLabs=Analyzer.SourceLabs(pixels,token)};
                    Vectorizer.Rebuild(d,active,token);return d;
                },token);
            }
            source=nextSource;sourcePng=p.ImagePng;sourceName=p.SourceName;workImage=image;workCrop=wc;activeOptions=active;catalog=nextCatalog;draft=next;undo.Clear();selectedPixels=[];selectedPixel=-1;
            suppress=true;CropCanvas.SetSource(source,p.Crop);suppress=false;ApplyOptions(p.Options);needsGenerate=p.NeedsGenerate;projectPath=path;dirty=false;Title="Paletica Studio — "+Path.GetFileName(path);
            SourceInfo.Text=$"{sourceName}\n{source.PixelWidth} × {source.PixelHeight} px";CatalogInfo.Text=$"{catalog.Rows.Count} рецептов из таблиц + расчёт новых смесей.";RefreshAll();if(draft!=null)ShowResult("result");else ShowCrop();ProgressText.Text="Проект открыт. Можно продолжать правки.";
        });
    }
    GitPublication? publication;
    string publicationSettings="";
    async void Publish_Click(object sender,RoutedEventArgs e)
    {
        if(busy||draft==null||needsGenerate)return;
        GitExport export;
        try{var b=Storage.Bundle(draft,ReadOptions(),catalog);export=new(b.Manifest,b.Drawing);}catch(Exception ex){Error(ex);return;}
        var preferences=GitPreferences.Load();string settings=JsonSerializer.Serialize(preferences,Storage.Json);
        if(publication==null||publicationSettings!=settings){publication=new(preferences);publicationSettings=settings;}
        GitPublishResult? result=null;CancelButton.Content="Остановить публикацию";
        var progress=new Progress<(double,string)>(v=>{Progress.Value=v.Item1;ProgressText.Text=v.Item2;});
        bool ok=await Operation(async token=>{result=await publication.Publish(export,token,progress);});
        CancelButton.Content="Остановить расчёт";
        if(ok&&result!=null){Progress.Value=1;ProgressText.Text=result.Message;StatusText.Text=result.Message;}
    }
    void Git_Click(object sender,RoutedEventArgs e)
    {
        if(busy)return;GitExport? export=null;
        try{if(draft!=null&&!needsGenerate){var b=Storage.Bundle(draft,ReadOptions(),catalog);export=new(b.Manifest,b.Drawing);}}catch{}
        new GitDialog(export){Owner=this}.ShowDialog();
    }
    void Export_Click(object sender,RoutedEventArgs e)
    {
        if(draft==null||busy||needsGenerate)return;
        var menu=new ContextMenu{Placement=System.Windows.Controls.Primitives.PlacementMode.Bottom,HorizontalOffset=-120};var zip=new MenuItem{Header="ZIP: levels.json + images/…"};var folder=new MenuItem{Header="В новую папку…"};
        zip.Click+=(_,_)=>Export(false);folder.Click+=(_,_)=>Export(true);menu.Items.Add(zip);menu.Items.Add(folder);var git=new MenuItem{Header="Опубликовать"};git.Click+=(_,_)=>Publish_Click(this,new());menu.Items.Add(git);menu.PlacementTarget=ExportButton;menu.IsOpen=true;
    }
    void Export(bool folder)
    {
        if(draft==null||needsGenerate||busy)return;
        try
        {
            var options=ReadOptions();var issues=Storage.Validate(draft,options,catalog);if(issues.Count>0)throw new InvalidOperationException(string.Join("\n",issues));string path;
            if(folder)
            {
                var dialog=new OpenFolderDialog{Title="Выберите родительскую папку — внутри появится папка с ID уровня"};if(dialog.ShowDialog(this)!=true)return;
                path=Path.Combine(dialog.FolderName,options.Id);Storage.ExportFolder(path,draft,options,catalog);
            }
            else
            {
                var dialog=new SaveFileDialog{Title="Экспорт уровня Paletica",Filter="Комплект уровня ZIP|*.zip",FileName=options.Id+".zip",DefaultExt=".zip",AddExtension=true};if(dialog.ShowDialog(this)!=true)return;
                path=dialog.FileName;Storage.ExportZip(path,draft,options,catalog);
            }
            StatusText.Text="Уровень экспортирован: "+path;MessageBox.Show(this,"Комплект сохранён:\n"+path+"\n\nВ нём один новый уровень. Добавьте его в общий каталог, сохранив прежние уровни, и выполните серверную проверку. Для прямой публикации можно использовать кнопку «Опубликовать» в основном окне.","Экспорт завершён",MessageBoxButton.OK,MessageBoxImage.Information);
        }
        catch(Exception ex){Error(ex);}
    }
    void SavePreview_Click(object sender,RoutedEventArgs e)
    {
        if(draft==null||busy)return;
        var dialog=new SaveFileDialog{Title="Сохранить точное превью контуров",Filter="Изображение PNG|*.png",FileName=IdBox.Text+"-preview.png",DefaultExt=".png",AddExtension=true};
        if(dialog.ShowDialog(this)!=true)return;try{File.WriteAllBytes(dialog.FileName,Imaging.Png(Storage.Render(draft)));StatusText.Text="PNG сохранён: "+dialog.FileName;}catch(Exception ex){Error(ex);}
    }
    void ImportCsv_Click(object sender,RoutedEventArgs e)
    {
        var dialog=new OpenFileDialog{Title="Добавить подтверждённые смеси",Filter="Таблица CSV|*.csv"};if(dialog.ShowDialog(this)!=true)return;
        try
        {
            if(new FileInfo(dialog.FileName).Length>16*1024*1024)throw new FormatException("Таблица превышает 16 МиБ.");
            var rows=RecipeCatalog.ParseCsv(File.ReadAllText(dialog.FileName),Path.GetFileName(dialog.FileName));int before=catalog.Rows.Count;catalog.Import(rows);CatalogInfo.Text=$"{catalog.Rows.Count} рецептов. Добавлено {catalog.Rows.Count-before}.";MarkDirty();RefreshStatus();
        }
        catch(Exception ex){Error(ex);}
    }
    void ResultCanvas_PixelPicked(object? sender,PixelPickedEventArgs e)
    {
        if(draft==null||busy||e.Pixel<0||e.Pixel>=draft.Labels.Length)return;
        selectedPixel=e.Pixel;selectedOverride=draft.Overrides.FindIndex(o=>Array.IndexOf(o.Pixels,e.Pixel)>=0);
        if(selectedOverride>=0)selectedPixels=draft.Overrides[selectedOverride].Pixels;
        else
        {
            var occupied=draft.Overrides.SelectMany(o=>o.Pixels).ToHashSet();selectedPixels=draft.Patches[draft.PatchIds[e.Pixel]].Pixels.Where(p=>!occupied.Contains(p)).ToArray();
        }
        int colour=draft.Labels[e.Pixel];suppress=true;PatchColourBox.SelectedIndex=colour;PaletteList.SelectedIndex=colour;suppress=false;SelectedPalette();
        var point=new Point((e.Pixel%draft.Side+.5)*1000/draft.Side,(e.Pixel/draft.Side+.5)*1000/draft.Side);
        var region=draft.RegionIds.Length==draft.Labels.Length?draft.Regions[draft.RegionIds[e.Pixel]]:draft.Regions.LastOrDefault(r=>r.Geometry!.FillContains(point));
        double angle=selectedOverride>=0?draft.Overrides[selectedOverride].Angle:region?.Angle??0,width=selectedOverride>=0?draft.Overrides[selectedOverride].Width:region?.Width??12;
        AngleBox.Text=angle.ToString("0.##",CultureInfo.CurrentCulture);WidthBox.Text=width.ToString("0.##",CultureInfo.CurrentCulture);
        PatchInfo.Text=$"Выбран участок: {selectedPixels.Length:N0} пикселей. Цвет {draft.Palette[colour].Id}.";InspectorTabs.SelectedIndex=1;ResultCanvas.SelectPixels(selectedPixels);RefreshStatus();
    }
    async void ApplyPatch_Click(object sender,RoutedEventArgs e)
    {
        if(draft==null||busy||selectedPixels.Length==0||PatchColourBox.SelectedIndex<0)return;
        try
        {
            if(!TryDouble(AngleBox.Text,out double angle)||!TryDouble(WidthBox.Text,out double width)||width<=0||width>1000)throw new FormatException("Укажите конечный угол и ширину кисти от 0 до 1000 (не включая 0).");
            var candidate=draft.CopyForUndo();var pixels=(int[])selectedPixels.Clone();foreach(int p in pixels)candidate.Labels[p]=(byte)PatchColourBox.SelectedIndex;
            var ov=new PatchOverride{Pixels=pixels,Angle=((angle%180)+180)%180,Width=width};if(selectedOverride>=0){ov.Id=candidate.Overrides[selectedOverride].Id;candidate.Overrides[selectedOverride]=ov;}else candidate.Overrides.Add(ov);
            await RebuildAsync(candidate);
        }
        catch(Exception ex){Error(ex);}
    }
    async void ResetPatch_Click(object sender,RoutedEventArgs e)
    {
        if(draft==null||busy||selectedOverride<0)return;var candidate=draft.CopyForUndo();candidate.Overrides.RemoveAt(selectedOverride);await RebuildAsync(candidate);
    }
    static bool TryDouble(string text,out double value)=>double.TryParse(text.Replace(',','.'),NumberStyles.Float,CultureInfo.InvariantCulture,out value)&&double.IsFinite(value);
    void ClosingWindow(object? sender,CancelEventArgs e)
    {
        if(busy){e.Cancel=true;closeAfter=true;cancellation?.Cancel();return;}
        if(!ConfirmDiscard())e.Cancel=true;
    }
    void Keys(object sender,KeyEventArgs e)
    {
        if(e.Key==Key.Escape&&busy){cancellation?.Cancel();e.Handled=true;return;}
        if(e.Key==Key.Escape&&!busy&&(MergeBox.IsDropDownOpen||PatchColourBox.IsDropDownOpen))return;
        if(e.Key==Key.Escape&&!busy){ClearSelection_Click(this,new());e.Handled=true;return;}
        if((Keyboard.Modifiers&ModifierKeys.Control)==0||busy)return;
        if(e.Key==Key.S){SaveProject();e.Handled=true;}
        else if(e.Key==Key.O){OpenImage_Click(this,new());e.Handled=true;}
        else if(e.Key==Key.E){Export_Click(this,new());e.Handled=true;}
        else if(e.Key==Key.Z&&Keyboard.FocusedElement is not TextBox){Undo_Click(this,new());e.Handled=true;}
    }
}
